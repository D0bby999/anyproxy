#include "pb_internal.h"
#include <tlhelp32.h>



void *pidtbl_reserve(DWORD need)
{
    if (need > g_pidtbl_cap)
    {
        DWORD newcap = g_pidtbl_cap ? g_pidtbl_cap : 16384;
        while (newcap < need)
        {
            if (newcap > (0xFFFFFFFFu / 2)) { newcap = need; break; }
            newcap *= 2;
        }
        char *nb = (char *)realloc(g_pidtbl_buf, newcap);
        if (nb == NULL) return NULL;
        g_pidtbl_buf = nb;
        g_pidtbl_cap = newcap;
    }
    return g_pidtbl_buf;
}

static void *owner_table_fetch(BOOL udp, ULONG af)
{
    DWORD size = 0, rc;
#define OWNER_CALL(buf, szp) (udp ? GetExtendedUdpTable((buf), (szp), FALSE, af, UDP_TABLE_OWNER_PID, 0) \
                                  : GetExtendedTcpTable((buf), (szp), FALSE, af, TCP_TABLE_OWNER_PID_ALL, 0))
    if (g_pidtbl_buf != NULL)
    {
        size = g_pidtbl_cap;
        rc = OWNER_CALL(g_pidtbl_buf, &size);
        if (rc == NO_ERROR) return g_pidtbl_buf;
        if (rc != ERROR_INSUFFICIENT_BUFFER) return NULL;
    }
    else
    {
        rc = OWNER_CALL(NULL, &size);
        if (rc != ERROR_INSUFFICIENT_BUFFER && rc != NO_ERROR) return NULL;
    }
    for (int attempt = 0; attempt < 4; attempt++)
    {
        size += size / 4 + 4096;
        void *t = pidtbl_reserve(size);
        if (t == NULL) return NULL;
        DWORD got = size;
        rc = OWNER_CALL(t, &got);
        if (rc == NO_ERROR) return t;
        if (rc != ERROR_INSUFFICIENT_BUFFER) return NULL;
        size = got;
    }
    return NULL;
#undef OWNER_CALL
}

DWORD get_process_id_from_connection(UINT32 src_ip, UINT16 src_port)
{
    DWORD cached_pid = get_cached_pid(src_ip, src_port, FALSE);
    if (cached_pid != 0)
        return cached_pid;

    DWORD pid = sockmap_lookup_tcp(src_port);
    if (pid != 0)
    {
        cache_pid(src_ip, src_port, pid, FALSE);
        return pid;
    }
    sockmap_note_scan();

    MIB_TCPTABLE_OWNER_PID *tcp_table = (MIB_TCPTABLE_OWNER_PID *)owner_table_fetch(FALSE, AF_INET);
    if (tcp_table == NULL)
    {
        return 0;
    }

    for (DWORD i = 0; i < tcp_table->dwNumEntries; i++)
    {
        MIB_TCPROW_OWNER_PID *row = &tcp_table->table[i];

        if (row->dwOwningPid == 0)
            continue;

        if (row->dwLocalAddr == src_ip &&
            ntohs((UINT16)row->dwLocalPort) == src_port)
        {
            pid = row->dwOwningPid;
            break;
        }
    }

    if (pid != 0)
        cache_pid(src_ip, src_port, pid, FALSE);

    return pid;
}

DWORD get_process_id_from_udp_connection(UINT32 src_ip, UINT16 src_port)
{
    DWORD cached_pid = get_cached_pid(src_ip, src_port, TRUE);
    if (cached_pid != 0)
        return cached_pid;

    DWORD pid = 0;

    MIB_UDPTABLE_OWNER_PID *udp_table = (MIB_UDPTABLE_OWNER_PID *)owner_table_fetch(TRUE, AF_INET);
    if (udp_table == NULL)
    {
        return 0;
    }

    for (DWORD i = 0; i < udp_table->dwNumEntries; i++)
    {
        MIB_UDPROW_OWNER_PID *row = &udp_table->table[i];

        if (row->dwLocalAddr == src_ip &&
            ntohs((UINT16)row->dwLocalPort) == src_port)
        {
            pid = row->dwOwningPid;
            break;
        }
    }

    if (pid == 0)
    {
        for (DWORD i = 0; i < udp_table->dwNumEntries; i++)
        {
            MIB_UDPROW_OWNER_PID *row = &udp_table->table[i];

            if (row->dwLocalAddr == 0 &&
                ntohs((UINT16)row->dwLocalPort) == src_port)
            {
                pid = row->dwOwningPid;
                break;
            }
        }
    }

    if (pid != 0)
        cache_pid(src_ip, src_port, pid, TRUE);

    return pid;
}

DWORD get_process_id_from_connection_v6(const UINT8 src_ip6[16], UINT16 src_port)
{
    DWORD pid = sockmap_lookup_tcp(src_port);
    if (pid != 0) return pid;
    sockmap_note_scan();

    MIB_TCP6TABLE_OWNER_PID *tcp_table = (MIB_TCP6TABLE_OWNER_PID *)owner_table_fetch(FALSE, AF_INET6);
    if (!tcp_table) return 0;
    for (DWORD i = 0; i < tcp_table->dwNumEntries; i++)
    {
        MIB_TCP6ROW_OWNER_PID *row = &tcp_table->table[i];
        if (row->dwOwningPid == 0) continue;
        if (ntohs((UINT16)row->dwLocalPort) == src_port &&
            memcmp(row->ucLocalAddr, src_ip6, 16) == 0)
        {
            pid = row->dwOwningPid;
            break;
        }
    }
    return pid;
}

DWORD get_process_id_from_udp_connection_v6(const UINT8 src_ip6[16], UINT16 src_port)
{
    DWORD pid = 0;

    MIB_UDP6TABLE_OWNER_PID *udp_table = (MIB_UDP6TABLE_OWNER_PID *)owner_table_fetch(TRUE, AF_INET6);
    if (udp_table)
    {
        for (DWORD i = 0; i < udp_table->dwNumEntries; i++)
        {
            MIB_UDP6ROW_OWNER_PID *row = &udp_table->table[i];
            if (ntohs((UINT16)row->dwLocalPort) == src_port &&
                (memcmp(row->ucLocalAddr, src_ip6, 16) == 0 ||
                 memcmp(row->ucLocalAddr, "\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0", 16) == 0))
            {
                pid = row->dwOwningPid;
                break;
            }
        }
    }
    return pid;
}

static BOOL process_basename_from_snapshot(DWORD pid, char *name, DWORD name_size)
{
    HANDLE snap = CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0);
    if (snap == INVALID_HANDLE_VALUE) return FALSE;
    PROCESSENTRY32W pe; pe.dwSize = sizeof(pe);
    BOOL found = FALSE;
    if (Process32FirstW(snap, &pe))
    {
        do {
            if (pe.th32ProcessID == pid)
            {
                found = WideCharToMultiByte(CP_UTF8, 0, pe.szExeFile, -1, name, (int)name_size, NULL, NULL) > 0;
                break;
            }
        } while (Process32NextW(snap, &pe));
    }
    CloseHandle(snap);
    return found;
}

BOOL get_process_name_from_pid(DWORD pid, char *name, DWORD name_size)
{
    HANDLE hProcess;
    WCHAR full_path_w[MAX_PATH];
    DWORD path_len = MAX_PATH;

    if (pid == 0)
    {
        return FALSE;
    }

    if (pid == 4)
    {
        strncpy_s(name, name_size, "System", _TRUNCATE);
        return TRUE;
    }

    hProcess = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, FALSE, pid);
    if (hProcess == NULL)
    {
        return process_basename_from_snapshot(pid, name, name_size);
    }

    if (QueryFullProcessImageNameW(hProcess, 0, full_path_w, &path_len))
    {
        int converted = WideCharToMultiByte(CP_UTF8, 0, full_path_w, -1, name, (int)name_size, NULL, NULL);
        CloseHandle(hProcess);
        return converted > 0;
    }

    CloseHandle(hProcess);
    return process_basename_from_snapshot(pid, name, name_size);
}

UINT32 pid_cache_hash(UINT32 src_ip, UINT16 src_port, BOOL is_udp)
{
    UINT32 hash = src_ip ^ ((UINT32)src_port << 16) ^ (is_udp ? 0x80000000 : 0);
    return hash % PID_CACHE_SIZE;
}

DWORD get_cached_pid(UINT32 src_ip, UINT16 src_port, BOOL is_udp)
{
    UINT32 hash = pid_cache_hash(src_ip, src_port, is_udp);
    ULONGLONG current_time = GetTickCount64();
    DWORD pid = 0;

    AcquireSRWLockShared(&lock);

    PID_CACHE_ENTRY *entry = pid_cache[hash];
    while (entry != NULL)
    {
        if (entry->src_ip == src_ip &&
            entry->src_port == src_port &&
            entry->is_udp == is_udp)
        {
            pid = (current_time - entry->timestamp < PID_CACHE_TTL_MS) ? entry->pid : 0;
            break;
        }
        entry = entry->next;
    }

    ReleaseSRWLockShared(&lock);
    return pid;
}

void cache_pid(UINT32 src_ip, UINT16 src_port, DWORD pid, BOOL is_udp)
{
    UINT32 hash = pid_cache_hash(src_ip, src_port, is_udp);
    ULONGLONG current_time = GetTickCount64();

    AcquireSRWLockExclusive(&lock);

    PID_CACHE_ENTRY *entry = pid_cache[hash];
    while (entry != NULL)
    {
        if (entry->src_ip == src_ip &&
            entry->src_port == src_port &&
            entry->is_udp == is_udp)
        {
            entry->pid = pid;
            entry->timestamp = current_time;
            ReleaseSRWLockExclusive(&lock);
            return;
        }
        entry = entry->next;
    }

    PID_CACHE_ENTRY *new_entry = (PID_CACHE_ENTRY *)malloc(sizeof(PID_CACHE_ENTRY));
    if (new_entry != NULL)
    {
        new_entry->src_ip = src_ip;
        new_entry->src_port = src_port;
        new_entry->pid = pid;
        new_entry->timestamp = current_time;
        new_entry->is_udp = is_udp;
        new_entry->next = pid_cache[hash];
        pid_cache[hash] = new_entry;
    }

    ReleaseSRWLockExclusive(&lock);
}

void clear_pid_cache(void)
{
    AcquireSRWLockExclusive(&lock);

    for (int i = 0; i < PID_CACHE_SIZE; i++)
    {
        while (pid_cache[i] != NULL)
        {
            PID_CACHE_ENTRY *to_free = pid_cache[i];
            pid_cache[i] = pid_cache[i]->next;
            free(to_free);
        }
    }

    ReleaseSRWLockExclusive(&lock);
}

void remove_cached_pid(UINT32 src_ip, UINT16 src_port, BOOL is_udp)
{
    UINT32 hash = pid_cache_hash(src_ip, src_port, is_udp);

    AcquireSRWLockExclusive(&lock);
    PID_CACHE_ENTRY **pp = &pid_cache[hash];
    while (*pp != NULL)
    {
        if ((*pp)->src_ip == src_ip && (*pp)->src_port == src_port && (*pp)->is_udp == is_udp)
        {
            PID_CACHE_ENTRY *to_free = *pp;
            *pp = (*pp)->next;
            free(to_free);
            break;
        }
        pp = &(*pp)->next;
    }
    ReleaseSRWLockExclusive(&lock);
}

void cleanup_stale_pid_cache(void)
{
    ULONGLONG now = GetTickCount64();

    AcquireSRWLockExclusive(&lock);
    for (int i = 0; i < PID_CACHE_SIZE; i++)
    {
        PID_CACHE_ENTRY **pp = &pid_cache[i];
        while (*pp != NULL)
        {
            if (now - (*pp)->timestamp >= PID_CACHE_TTL_MS)
            {
                PID_CACHE_ENTRY *to_free = *pp;
                *pp = (*pp)->next;
                free(to_free);
            }
            else
            {
                pp = &(*pp)->next;
            }
        }
    }
    ReleaseSRWLockExclusive(&lock);
}

