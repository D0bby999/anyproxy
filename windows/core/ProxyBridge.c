#include "pb_internal.h"


PROXY_CONFIG g_proxy_configs[MAX_PROXY_CONFIGS];
int g_proxy_config_count = 0;
UINT32 g_next_config_id = 1;

CONNECTION_INFO *connection_hash_table[CONNECTION_HASH_SIZE] = {NULL};
CONNECTION_INFO *connection_rev_table[CONNECTION_HASH_SIZE] = {NULL};
LOGGED_CONNECTION *logged_connections = NULL;
int g_logged_count = 0;
PROCESS_RULE *rules_list = NULL;
UINT32 g_next_rule_id = 1;
SRWLOCK lock;

SRWLOCK g_rules_lock;
HANDLE windivert_handle = INVALID_HANDLE_VALUE;
HANDLE packet_thread[NUM_PACKET_THREADS] = {NULL};
HANDLE proxy_thread = NULL;
HANDLE udp_relay_thread = NULL;
HANDLE cleanup_thread = NULL;
PID_CACHE_ENTRY *pid_cache[PID_CACHE_SIZE] = {NULL};
volatile BOOL g_has_active_rules = FALSE;
volatile BOOL g_has_domain_rules = FALSE;
volatile BOOL g_proxy_enabled = TRUE;
SOCKET udp_relay_socket = INVALID_SOCKET;
SOCKET udp_relay_socket6 = INVALID_SOCKET;
volatile BOOL running = FALSE;
DWORD g_current_process_id = 0;

BOOL g_traffic_logging_enabled = TRUE;

DNS_CACHE_ENTRY    *g_dns_cache[DNS_CACHE_BUCKETS];
DNS_CACHE_ENTRY_V6 *g_dns_cache_v6[DNS_CACHE_BUCKETS];
SRWLOCK             g_dns_cache_lock;

volatile LONG port_decided_bitmap[2048] = {0};
volatile LONG port_direct_bitmap[2048]  = {0};

UINT16 g_local_relay_port = LOCAL_PROXY_PORT;
LogCallback g_log_callback = NULL;
ConnectionCallback g_connection_callback = NULL;

char  *g_pidtbl_buf = NULL;
DWORD  g_pidtbl_cap = 0;

static BOOL is_proxy_server_endpoint(UINT32 dst_ip, UINT16 dst_port)
{
    int n = g_proxy_config_count;
    if (n > MAX_PROXY_CONFIGS) n = MAX_PROXY_CONFIGS;
    for (int i = 0; i < n; i++)
    {
        const PROXY_CONFIG *c = &g_proxy_configs[i];
        if (c->config_id != 0 && c->port == dst_port && c->resolved_ip == dst_ip)
            return TRUE;
    }
    return FALSE;
}

static BOOL is_proxy_udp_endpoint(UINT32 ip, UINT16 port_host)
{
    int n = g_proxy_config_count;
    if (n > MAX_PROXY_CONFIGS) n = MAX_PROXY_CONFIGS;
    for (int i = 0; i < n; i++)
    {
        const PROXY_CONFIG *c = &g_proxy_configs[i];
        if (c->config_id != 0 && c->udp_connected &&
            c->udp_relay_addr.sin_addr.s_addr == ip && ntohs(c->udp_relay_addr.sin_port) == port_host)
            return TRUE;
    }
    return FALSE;
}

static void reset_stale_tcp_state(UINT16 sp, BOOL is_ipv6)
{
    if (sp == g_local_relay_port) return;
    if (port_is_decided(sp) || is_connection_tracked(sp, FALSE, is_ipv6))
    {
        remove_connection(sp, FALSE, is_ipv6);
        port_clear(sp);
    }
}

static volatile LONG g_send_fail = 0;
static BOOL pb_divert_send(HANDLE h, PVOID pkt, UINT len, const WINDIVERT_ADDRESS *addr)
{
    if (WinDivertSend(h, pkt, len, NULL, addr))
        return TRUE;
    DWORD err = GetLastError();
    LONG n = InterlockedIncrement(&g_send_fail);
    if (n <= 10 || n % 500 == 0)
    {
        PWINDIVERT_IPHDR ip4 = NULL; PWINDIVERT_IPV6HDR ip6 = NULL; PWINDIVERT_TCPHDR t = NULL; PWINDIVERT_UDPHDR u = NULL;
        WinDivertHelperParsePacket(pkt, len, &ip4, &ip6, NULL, NULL, NULL, &t, &u, NULL, NULL, NULL, NULL);
        log_message("WinDivertSend failed (error %lu, %ld total): %s %s %u bytes%s%s%s",
                    err, n, ip4 ? "IPv4" : ip6 ? "IPv6" : "?", t ? "TCP" : u ? "UDP" : "?", len,
                    addr->Outbound ? " outbound" : " inbound", addr->Loopback ? " loopback" : "",
                    (t && t->Syn) ? " SYN" : (t && t->Fin) ? " FIN" : (t && t->Rst) ? " RST" : "");
    }
    return FALSE;
}
#define WinDivertSend(h, p, l, s, a) pb_divert_send((h), (p), (l), (a))

DWORD WINAPI packet_processor(LPVOID arg)
{
    unsigned char packet[MAXBUF];
    UINT packet_len;
    WINDIVERT_ADDRESS addr;
    PWINDIVERT_IPHDR ip_header;
    PWINDIVERT_TCPHDR tcp_header;
    PWINDIVERT_UDPHDR udp_header;
    DWORD recv_fail_streak = 0;

    while (running)
    {
        if (!WinDivertRecv(windivert_handle, packet, sizeof(packet), &packet_len, &addr))
        {
            DWORD err = GetLastError();
            if (!running || err == ERROR_INVALID_HANDLE || err == ERROR_NO_DATA || err == ERROR_OPERATION_ABORTED)
                break;

            recv_fail_streak++;
            if (recv_fail_streak == 1 || recv_fail_streak % 1000 == 0)
                log_message("Failed to receive packet (%lu), %lu consecutive failures", err, recv_fail_streak);
            if (recv_fail_streak == 5000)
                log_message("Packet capture keeps failing (%lu) - traffic is not being redirected. Restart ProxyBridge.", err);
            if (recv_fail_streak > 10)
                Sleep(recv_fail_streak > 1000 ? 100 : 5);
            continue;
        }
        recv_fail_streak = 0;

        PWINDIVERT_IPV6HDR ipv6_header = NULL;
        WinDivertHelperParsePacket(packet, packet_len, &ip_header, &ipv6_header, NULL,
            NULL, NULL, &tcp_header, &udp_header, NULL, NULL, NULL, NULL);

        if (ip_header == NULL)
        {
            if (ipv6_header == NULL) { continue; }

            if (tcp_header == NULL && udp_header != NULL)
            {
                if (addr.Outbound)
                {
                    UINT16 sp = ntohs(udp_header->SrcPort);
                    UINT16 dp = ntohs(udp_header->DstPort);

                    if (sp == LOCAL_UDP_RELAY_PORT)
                    {
                        UINT16 client_sp = ntohs(udp_header->DstPort);
                        UINT8  orig_dst6[16]; UINT16 orig_dp = 0; UINT32 dummy = 0;
                        if (get_connection_full_v6(client_sp, TRUE, orig_dst6, &orig_dp, &dummy))
                        {
                            memcpy(ipv6_header->SrcAddr, orig_dst6, 16);
                            udp_header->SrcPort = htons(orig_dp);
                        }
                        static const UINT8 _lb6r[16]={0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1};
                        if (memcmp(ipv6_header->DstAddr, _lb6r, 16) != 0)
                            addr.Outbound = FALSE;
                        goto ipv6u_send;
                    }

                    if (udp_flow_validate(sp, TRUE, 0, (const UINT8*)ipv6_header->DstAddr, dp))
                    {
                        udp_header->DstPort = htons(LOCAL_UDP_RELAY_PORT);
                        static const UINT8 _lb6u2[16]={0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1};
                        BOOL both_lb=(memcmp(ipv6_header->SrcAddr,_lb6u2,16)==0&&memcmp(ipv6_header->DstAddr,_lb6u2,16)==0);
                        if (!both_lb)
                        {
                            UINT32 tmp[4];
                            memcpy(tmp,ipv6_header->DstAddr,16);
                            memcpy(ipv6_header->DstAddr,ipv6_header->SrcAddr,16);
                            memcpy(ipv6_header->SrcAddr,tmp,16);
                            addr.Outbound = FALSE;
                        }
                        goto ipv6u_send;
                    }

                    if (is_ipv6_multicast_or_linklocal((const UINT8*)ipv6_header->DstAddr))
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }

                    if (!g_has_active_rules && g_connection_callback == NULL)
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }

                    if (udp_direct_cached(TRUE, ipv6_header->DstAddr, sp, dp))
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }

                    RuleAction action6u;
                    DWORD pid6u = 0;
                    UINT32 pcid6u = 0;
                    action6u = check_process_rule_v6((const UINT8*)ipv6_header->SrcAddr, sp, (const UINT8*)ipv6_header->DstAddr, dp, TRUE, &pid6u, &pcid6u);
                    if (action6u == RULE_ACTION_DIRECT && pid6u > 0)
                        udp_direct_remember(TRUE, ipv6_header->DstAddr, sp, dp);

                    if (action6u == RULE_ACTION_PROXY && !g_tl_rule_localhost)
                    {
                        const UINT8 *d6=(const UINT8*)ipv6_header->DstAddr;
                        static const UINT8 lb6[16]={0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1};
                        static const UINT8 v4p[12]={0,0,0,0,0,0,0,0,0,0,0xff,0xff};
                        if (memcmp(d6,lb6,16)==0||(memcmp(d6,v4p,12)==0&&d6[12]==127))
                            action6u = RULE_ACTION_DIRECT;
                    }

                    if (action6u == RULE_ACTION_PROXY && (dp == 546 || dp == 547))
                        action6u = RULE_ACTION_DIRECT;

                    if (g_connection_callback != NULL && pid6u > 0)
                    {
                        const UINT32 *dw6 = (const UINT32 *)ipv6_header->DstAddr;
                        UINT32 v6key = dw6[0] ^ dw6[1] ^ dw6[2] ^ dw6[3];

                        char pname[MAX_PROCESS_NAME];
                        if (get_process_name_from_pid(pid6u, pname, sizeof(pname)))
                        {
                            if (connection_log_wanted(pid6u, v6key, dp, sp, TRUE, action6u))
                            {
                                char dstr[64];
                                inet_ntop(AF_INET6, ipv6_header->DstAddr, dstr, sizeof(dstr));
                                char pinfo[128];
                                if (action6u==RULE_ACTION_PROXY){PROXY_CONFIG*pc=find_proxy_config(pcid6u);if(pc)snprintf(pinfo,sizeof(pinfo),"Proxy %s://%s:%d (UDP)",pc->type==PROXY_TYPE_HTTP?"HTTP":"SOCKS5",pc->host,pc->port);else snprintf(pinfo,sizeof(pinfo),"Proxy (UDP)");}
                                else if(action6u==RULE_ACTION_DIRECT) snprintf(pinfo,sizeof(pinfo),"Direct (UDP)");
                                else snprintf(pinfo,sizeof(pinfo),"Blocked (UDP)");
                                g_connection_callback(extract_filename(pname),pid6u,dstr,dp,pinfo);
                                if(g_traffic_logging_enabled) add_logged_connection(pid6u,v6key,dp,action6u);
                            }
                        }
                    }

                    if (action6u == RULE_ACTION_BLOCK) continue;

                    if (action6u == RULE_ACTION_PROXY)
                    {
                        PROXY_CONFIG *pc6u = find_proxy_config(pcid6u);
                        if (pc6u == NULL || pc6u->type != PROXY_TYPE_SOCKS5)
                        {
                            continue;
                        }
                        add_connection_v6(sp, TRUE, (const UINT8*)ipv6_header->SrcAddr, (const UINT8*)ipv6_header->DstAddr, dp, pcid6u, pid6u, g_tl_rule_id);

                        udp_header->DstPort = htons(LOCAL_UDP_RELAY_PORT);
                        static const UINT8 _lb6up[16]={0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1};
                        BOOL both_lb=(memcmp(ipv6_header->SrcAddr,_lb6up,16)==0&&memcmp(ipv6_header->DstAddr,_lb6up,16)==0);
                        if (both_lb)
                        {
                            memset(ipv6_header->DstAddr, 0, 16);
                            ((UINT8*)ipv6_header->DstAddr)[15] = 1;
                        }
                        else
                        {
                            UINT32 tmp[4];
                            memcpy(tmp, ipv6_header->DstAddr, 16);
                            memcpy(ipv6_header->DstAddr, ipv6_header->SrcAddr, 16);
                            memcpy(ipv6_header->SrcAddr, tmp, 16);
                            addr.Outbound = FALSE;
                        }
                        goto ipv6u_send;
                    }
                    else
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }
                }
                else
                {
                    if (udp_header->DstPort != htons(LOCAL_UDP_RELAY_PORT))
                    {
                        if (ntohs(udp_header->SrcPort) == 53)
                        {
                            const UINT8 *udp_payload6 = (const UINT8 *)udp_header + sizeof(WINDIVERT_UDPHDR);
                            int udp_payload6_len = (int)(ntohs(udp_header->Length) - sizeof(WINDIVERT_UDPHDR));
                            if (udp_payload6_len > 0)
                                snoop_dns_response(udp_payload6, udp_payload6_len);
                        }
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }
                }

            ipv6u_send:
                WinDivertHelperCalcChecksums(packet, packet_len, &addr, 0);
                WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                continue;
            }

            if (tcp_header == NULL)
            {
                WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                continue;
            }

            if (addr.Outbound)
            {
                UINT16 sp = ntohs(tcp_header->SrcPort);
                UINT16 dp = ntohs(tcp_header->DstPort);

                if (tcp_header->Syn && !tcp_header->Ack)
                    reset_stale_tcp_state(sp, TRUE);

                if (port_is_decided(sp))
                {
                    BOOL was_direct = port_is_direct(sp);
                    if (tcp_header->Fin || tcp_header->Rst) port_clear(sp);
                    if (was_direct)
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }
                }

                if (sp == (UINT16)g_local_relay_port)
                {
                    UINT16 client_sp = ntohs(tcp_header->DstPort);
                    UINT8  orig_dst6[16];
                    UINT16 orig_dst_port = 0;
                    UINT32 dummy_cfg = 0;
                    get_connection_full_v6(client_sp, FALSE, orig_dst6, &orig_dst_port, &dummy_cfg);
                    if (orig_dst_port) tcp_header->SrcPort = htons(orig_dst_port);

                    static const UINT8 _lb6[16] = {0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1};
                    BOOL both_lb = (memcmp(ipv6_header->SrcAddr, _lb6, 16) == 0 &&
                                    memcmp(ipv6_header->DstAddr, _lb6, 16) == 0);
                    if (!both_lb)
                    {
                        UINT32 tmp[4];
                        memcpy(tmp, ipv6_header->DstAddr, 16);
                        memcpy(ipv6_header->DstAddr, ipv6_header->SrcAddr, 16);
                        memcpy(ipv6_header->SrcAddr, tmp, 16);
                        addr.Outbound = FALSE;
                    }
                    if (tcp_header->Rst) remove_connection(client_sp, FALSE, TRUE);
                    else if (tcp_header->Fin) connection_fin(client_sp, TRUE, 2);
                    goto ipv6_send;
                }

                if (is_connection_tracked(sp, FALSE, TRUE))
                {
                    if (tcp_header->Rst) { remove_connection(sp, FALSE, TRUE); port_clear(sp); }
                    else if (tcp_header->Fin) connection_fin(sp, TRUE, 1);
                    tcp_header->DstPort = htons(g_local_relay_port);

                    static const UINT8 _lb6t[16] = {0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1};
                    BOOL both_lb = (memcmp(ipv6_header->SrcAddr, _lb6t, 16) == 0 &&
                                    memcmp(ipv6_header->DstAddr, _lb6t, 16) == 0);
                    if (!both_lb)
                    {
                        UINT32 tmp[4];
                        memcpy(tmp, ipv6_header->DstAddr, 16);
                        memcpy(ipv6_header->DstAddr, ipv6_header->SrcAddr, 16);
                        memcpy(ipv6_header->SrcAddr, tmp, 16);
                        addr.Outbound = FALSE;
                    }
                    goto ipv6_send;
                }

                if (tcp_header->Fin || tcp_header->Rst)
                {
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }

                if (is_ipv6_multicast_or_linklocal((const UINT8*)ipv6_header->DstAddr))
                {
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }

                if (!g_has_active_rules && g_connection_callback == NULL)
                {
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }

                RuleAction action6;
                DWORD pid6 = 0;
                UINT32 proxy_config_id6 = 0;
                action6 = check_process_rule_v6((const UINT8*)ipv6_header->SrcAddr, sp, (const UINT8*)ipv6_header->DstAddr, dp, FALSE, &pid6, &proxy_config_id6);

                if (action6 == RULE_ACTION_PROXY && !g_tl_rule_localhost)
                {
                    const UINT8 *dst6 = (const UINT8*)ipv6_header->DstAddr;
                    static const UINT8 loopback6[16] = {0,0,0,0, 0,0,0,0, 0,0,0,0, 0,0,0,1};
                    static const UINT8 v4mapped_pfx[12] = {0,0,0,0, 0,0,0,0, 0,0,0xff,0xff};
                    BOOL is_lb6 = (memcmp(dst6, loopback6, 16) == 0);
                    BOOL is_v4mapped_lb = (!is_lb6 && memcmp(dst6, v4mapped_pfx, 12) == 0 && dst6[12] == 127);
                    if (is_lb6 || is_v4mapped_lb)
                        action6 = RULE_ACTION_DIRECT;
                }

                if (g_connection_callback != NULL && tcp_header->Syn && !tcp_header->Ack && pid6 > 0)
                {
                    const UINT32 *dw6 = (const UINT32 *)ipv6_header->DstAddr;
                    UINT32 v6key = dw6[0] ^ dw6[1] ^ dw6[2] ^ dw6[3];

                    char process_name[MAX_PROCESS_NAME];
                    if (get_process_name_from_pid(pid6, process_name, sizeof(process_name)))
                    {
                        if (connection_log_wanted(pid6, v6key, dp, sp, FALSE, action6))
                        {
                            char dest_ip_str[64];
                            const UINT8 *d6 = (const UINT8*)ipv6_header->DstAddr;
                            inet_ntop(AF_INET6, d6, dest_ip_str, sizeof(dest_ip_str));

                            char proxy_info[128];
                            if (action6 == RULE_ACTION_PROXY)
                            {
                                PROXY_CONFIG *pcfg = find_proxy_config(proxy_config_id6);
                                if (pcfg != NULL)
                                    snprintf(proxy_info, sizeof(proxy_info), "Proxy %s://%s:%d",
                                        pcfg->type == PROXY_TYPE_HTTP ? "HTTP" : "SOCKS5",
                                        pcfg->host, pcfg->port);
                                else
                                    snprintf(proxy_info, sizeof(proxy_info), "Proxy");
                            }
                            else if (action6 == RULE_ACTION_DIRECT)
                                snprintf(proxy_info, sizeof(proxy_info), "Direct");
                            else
                                snprintf(proxy_info, sizeof(proxy_info), "Blocked");

                            const char *display_name = extract_filename(process_name);
                            g_connection_callback(display_name, pid6, dest_ip_str, dp, proxy_info);

                            if (g_traffic_logging_enabled)
                                add_logged_connection(pid6, v6key, dp, action6);
                        }
                    }
                }

                if (action6 == RULE_ACTION_DIRECT)
                {
                    port_set_direct(sp);
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }
                else if (action6 == RULE_ACTION_BLOCK)
                {
                    port_set_decided(sp);
                    continue;
                }
                else if (action6 == RULE_ACTION_PROXY)
                {
                    add_connection_v6(sp, FALSE, (const UINT8*)ipv6_header->SrcAddr, (const UINT8*)ipv6_header->DstAddr, dp, proxy_config_id6, pid6, g_tl_rule_id);
                    port_set_decided(sp);
                    tcp_header->DstPort = htons(g_local_relay_port);

                    static const UINT8 _lb6p[16] = {0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1};
                    BOOL both_lb = (memcmp(ipv6_header->SrcAddr, _lb6p, 16) == 0 &&
                                    memcmp(ipv6_header->DstAddr, _lb6p, 16) == 0);
                    if (!both_lb)
                    {
                        UINT32 tmp[4];
                        memcpy(tmp, ipv6_header->DstAddr, 16);
                        memcpy(ipv6_header->DstAddr, ipv6_header->SrcAddr, 16);
                        memcpy(ipv6_header->SrcAddr, tmp, 16);
                        addr.Outbound = FALSE;
                    }
                    goto ipv6_send;
                }
            }
            else
            {
                if (tcp_header->DstPort != htons(g_local_relay_port))
                {
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }
            }

        ipv6_send:
            WinDivertHelperCalcChecksums(packet, packet_len, &addr, 0);
            WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
            continue;
        }

        if (udp_header != NULL && tcp_header == NULL)
        {
            if (addr.Outbound)
            {
                if (udp_header->SrcPort == htons(LOCAL_UDP_RELAY_PORT))
                {
                    UINT16 dst_port = ntohs(udp_header->DstPort);
                    UINT32 orig_dest_ip;
                    UINT16 orig_dest_port;

                    if (get_connection(dst_port, TRUE, &orig_dest_ip, &orig_dest_port))
                    {
                        ip_header->SrcAddr = orig_dest_ip;
                        udp_header->SrcPort = htons(orig_dest_port);

                        BYTE dst_first_octet = (ntohl(ip_header->DstAddr) >> 24) & 0xFF;
                        if (dst_first_octet != 127)
                            addr.Outbound = FALSE;
                    }
                    else
                    {
                        log_message("[UDP RELAY] No tracked connection for relay response to port %d dropping", dst_port);
                        continue;
                    }
                }
                else if (is_proxy_udp_endpoint(ip_header->DstAddr, ntohs(udp_header->DstPort)) ||
                         is_proxy_udp_endpoint(ip_header->SrcAddr, ntohs(udp_header->SrcPort)))
                {
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }
                else if (udp_flow_validate(ntohs(udp_header->SrcPort), FALSE, ip_header->DstAddr, NULL, ntohs(udp_header->DstPort)))
                {
                    UINT16 src_port = ntohs(udp_header->SrcPort);
                    udp_header->DstPort = htons(LOCAL_UDP_RELAY_PORT);

                    BYTE src_first_octet = (ntohl(ip_header->SrcAddr) >> 24) & 0xFF;
                    BOOL src_is_loopback = (src_first_octet == 127);
                    if (src_is_loopback)
                    {
                        ip_header->DstAddr = htonl(INADDR_LOOPBACK);
                    }
                    else
                    {
                        UINT32 temp_addr = ip_header->DstAddr;
                        ip_header->DstAddr = ip_header->SrcAddr;
                        ip_header->SrcAddr = temp_addr;
                        addr.Outbound = FALSE;
                    }
                }
                else
                {
                    UINT16 src_port = ntohs(udp_header->SrcPort);
                    UINT32 src_ip = ip_header->SrcAddr;
                    UINT32 dest_ip = ip_header->DstAddr;
                    UINT16 dest_port = ntohs(udp_header->DstPort);

                    if (!g_has_active_rules && g_connection_callback == NULL)
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }

                    if (udp_direct_cached(FALSE, &dest_ip, src_port, dest_port))
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }

                    RuleAction action;
                    DWORD pid = 0;
                    UINT32 proxy_config_id = 0;

                    action = check_process_rule(src_ip, src_port, dest_ip, dest_port, TRUE, &pid, &proxy_config_id);
                    if (action == RULE_ACTION_DIRECT && pid > 0)
                        udp_direct_remember(FALSE, &dest_ip, src_port, dest_port);

                    BYTE dest_first_octet = (dest_ip >> 0) & 0xFF;
                    if (action == RULE_ACTION_PROXY && !g_tl_rule_localhost && dest_first_octet == 127)
                        action = RULE_ACTION_DIRECT;

                    if (action == RULE_ACTION_PROXY && is_broadcast_or_multicast(dest_ip))
                        action = RULE_ACTION_DIRECT;

                    if (action == RULE_ACTION_PROXY && (dest_port == 67 || dest_port == 68))
                        action = RULE_ACTION_DIRECT;

                    if (g_connection_callback != NULL && pid > 0)
                    {
                        char process_name[MAX_PROCESS_NAME];

                        if (pid > 0 && get_process_name_from_pid(pid, process_name, sizeof(process_name)))
                        {
                            if (connection_log_wanted(pid, dest_ip, dest_port, src_port, TRUE, action))
                            {
                                char dest_ip_str[32];
                                format_ip_address(dest_ip, dest_ip_str, sizeof(dest_ip_str));

                                char proxy_info[128];
                                if (action == RULE_ACTION_PROXY)
                                {
                                    PROXY_CONFIG *pcfg = find_proxy_config(proxy_config_id);
                                    if (pcfg != NULL)
                                        snprintf(proxy_info, sizeof(proxy_info), "Proxy %s://%s:%d (UDP)",
                                            pcfg->type == PROXY_TYPE_HTTP ? "HTTP" : "SOCKS5",
                                            pcfg->host, pcfg->port);
                                    else
                                        snprintf(proxy_info, sizeof(proxy_info), "Proxy (UDP)");
                                }
                                else if (action == RULE_ACTION_DIRECT)
                                {
                                    snprintf(proxy_info, sizeof(proxy_info), "Direct (UDP)");
                                }
                                else if (action == RULE_ACTION_BLOCK)
                                {
                                    snprintf(proxy_info, sizeof(proxy_info), "Blocked (UDP)");
                                }

                                const char* display_name = extract_filename(process_name);
                                g_connection_callback(display_name, pid, dest_ip_str, dest_port, proxy_info);

                                if (g_traffic_logging_enabled)
                                {
                                    add_logged_connection(pid, dest_ip, dest_port, action);
                                }
                            }
                        }
                    }

                    if (action == RULE_ACTION_BLOCK)
                    {
                        continue;
                    }

                    if (action == RULE_ACTION_PROXY)
                    {
                        add_connection(src_port, TRUE, src_ip, dest_ip, dest_port, proxy_config_id, pid, g_tl_rule_id);

                        udp_header->DstPort = htons(LOCAL_UDP_RELAY_PORT);

                        BYTE src_first_octet = (ntohl(ip_header->SrcAddr) >> 24) & 0xFF;
                        BOOL src_is_loopback = (src_first_octet == 127);

                        if (src_is_loopback)
                        {
                            ip_header->DstAddr = htonl(INADDR_LOOPBACK);
                        }
                        else
                        {
                            UINT32 temp_addr = ip_header->DstAddr;
                            ip_header->DstAddr = ip_header->SrcAddr;
                            ip_header->SrcAddr = temp_addr;
                            addr.Outbound = FALSE;
                        }

                    }
                    else
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }
                }
            }
            else
            {
                if (udp_header->DstPort != htons(LOCAL_UDP_RELAY_PORT))
                {
                    if (ntohs(udp_header->SrcPort) == 53)
                    {
                        const UINT8 *udp_payload = (const UINT8 *)udp_header + sizeof(WINDIVERT_UDPHDR);
                        int udp_payload_len = (int)(ntohs(udp_header->Length) - sizeof(WINDIVERT_UDPHDR));
                        if (udp_payload_len > 0)
                            snoop_dns_response(udp_payload, udp_payload_len);
                    }
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }

            }

            WinDivertHelperCalcChecksums(packet, packet_len, &addr, 0);
            WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
            continue;
        }
        if (tcp_header == NULL)
            continue;

        if (addr.Outbound)
        {
            {
                UINT16 sp = ntohs(tcp_header->SrcPort);

                if (sp != g_local_relay_port &&
                    is_proxy_server_endpoint(ip_header->DstAddr, ntohs(tcp_header->DstPort)))
                {
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }

                if (tcp_header->Syn && !tcp_header->Ack)
                {
                    remove_cached_pid(ip_header->SrcAddr, sp, FALSE);
                    reset_stale_tcp_state(sp, FALSE);
                }

                if (port_is_decided(sp))
                {
                    BOOL was_direct = port_is_direct(sp);
                    if (tcp_header->Fin || tcp_header->Rst)
                        port_clear(sp);
                    if (was_direct)
                    {
                        WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                        continue;
                    }
                }
            }

            if (tcp_header->SrcPort == htons(g_local_relay_port))
            {
                UINT16 dst_port = ntohs(tcp_header->DstPort);
                UINT32 orig_dest_ip;
                UINT16 orig_dest_port;

                if (get_connection(dst_port, FALSE, &orig_dest_ip, &orig_dest_port))
                    tcp_header->SrcPort = htons(orig_dest_port);

                BYTE src_first = (ntohl(ip_header->SrcAddr) >> 24) & 0xFF;
                BYTE dst_first = (ntohl(ip_header->DstAddr) >> 24) & 0xFF;
                BOOL is_loopback = (src_first == 127 && dst_first == 127);

                if (!is_loopback)
                {
                    UINT32 temp_addr = ip_header->DstAddr;
                    ip_header->DstAddr = ip_header->SrcAddr;
                    ip_header->SrcAddr = temp_addr;
                    addr.Outbound = FALSE;
                }

                if (tcp_header->Rst)
                    remove_connection(dst_port, FALSE, FALSE);
                else if (tcp_header->Fin)
                    connection_fin(dst_port, FALSE, 2);
            }
            else if (is_connection_tracked(ntohs(tcp_header->SrcPort), FALSE, FALSE))
            {
                UINT16 src_port = ntohs(tcp_header->SrcPort);

                if (tcp_header->Rst)
                {
                    remove_connection(src_port, FALSE, FALSE);
                    port_clear(src_port);
                }
                else if (tcp_header->Fin)
                    connection_fin(src_port, FALSE, 1);

                tcp_header->DstPort = htons(g_local_relay_port);

                BYTE src_first = (ntohl(ip_header->SrcAddr) >> 24) & 0xFF;
                BYTE dst_first = (ntohl(ip_header->DstAddr) >> 24) & 0xFF;
                BOOL is_loopback = (src_first == 127 && dst_first == 127);

                if (!is_loopback)
                {
                    UINT32 temp_addr = ip_header->DstAddr;
                    ip_header->DstAddr = ip_header->SrcAddr;
                    ip_header->SrcAddr = temp_addr;
                    addr.Outbound = FALSE;
                }

            }
            else
            {
                UINT16 src_port = ntohs(tcp_header->SrcPort);
                UINT32 src_ip = ip_header->SrcAddr;
                UINT32 orig_dest_ip = ip_header->DstAddr;
                UINT16 orig_dest_port = ntohs(tcp_header->DstPort);

                if (tcp_header->Fin || tcp_header->Rst)
                {
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }

                if (!g_has_active_rules && g_connection_callback == NULL)
                {
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }

                RuleAction action;
                DWORD pid = 0;
                UINT32 proxy_config_id = 0;

                action = check_process_rule(src_ip, src_port, orig_dest_ip, orig_dest_port, FALSE, &pid, &proxy_config_id);

                BYTE orig_dest_first_octet = (orig_dest_ip >> 0) & 0xFF;
                if (action == RULE_ACTION_PROXY && !g_tl_rule_localhost && orig_dest_first_octet == 127)
                    action = RULE_ACTION_DIRECT;

                if (action == RULE_ACTION_PROXY && is_broadcast_or_multicast(orig_dest_ip))
                    action = RULE_ACTION_DIRECT;

                if (g_connection_callback != NULL && tcp_header->Syn && !tcp_header->Ack && pid > 0)
                {
                    char process_name[MAX_PROCESS_NAME];
                    if (pid > 0 && get_process_name_from_pid(pid, process_name, sizeof(process_name)))
                    {
                        if (connection_log_wanted(pid, orig_dest_ip, orig_dest_port, src_port, FALSE, action))
                        {
                            char dest_ip_str[32];
                            snprintf(dest_ip_str, sizeof(dest_ip_str), "%d.%d.%d.%d",
                                (orig_dest_ip >> 0) & 0xFF, (orig_dest_ip >> 8) & 0xFF,
                                (orig_dest_ip >> 16) & 0xFF, (orig_dest_ip >> 24) & 0xFF);

                            char proxy_info[128];
                            if (action == RULE_ACTION_PROXY)
                            {
                                PROXY_CONFIG *pcfg = find_proxy_config(proxy_config_id);
                                if (pcfg != NULL)
                                    snprintf(proxy_info, sizeof(proxy_info), "Proxy %s://%s:%d",
                                        pcfg->type == PROXY_TYPE_HTTP ? "HTTP" : "SOCKS5",
                                        pcfg->host, pcfg->port);
                                else
                                    snprintf(proxy_info, sizeof(proxy_info), "Proxy");
                            }
                            else if (action == RULE_ACTION_DIRECT)
                            {
                                snprintf(proxy_info, sizeof(proxy_info), "Direct");
                            }
                            else if (action == RULE_ACTION_BLOCK)
                            {
                                snprintf(proxy_info, sizeof(proxy_info), "Blocked");
                            }

                            const char* display_name = extract_filename(process_name);
                            g_connection_callback(display_name, pid, dest_ip_str, orig_dest_port, proxy_info);

                            if (g_traffic_logging_enabled)
                            {
                                add_logged_connection(pid, orig_dest_ip, orig_dest_port, action);
                            }
                        }
                    }
                }

                if (action == RULE_ACTION_DIRECT)
                {
                    port_set_direct(src_port);
                    WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                    continue;
                }
                else if (action == RULE_ACTION_BLOCK)
                {
                    port_set_decided(src_port);
                    continue;
                }
                else if (action == RULE_ACTION_PROXY)
            {
                add_connection(src_port, FALSE, src_ip, orig_dest_ip, orig_dest_port, proxy_config_id, pid, g_tl_rule_id);
                port_set_decided(src_port);

                tcp_header->DstPort = htons(g_local_relay_port);

                BYTE src_first_octet = (ntohl(ip_header->SrcAddr) >> 24) & 0xFF;
                BYTE dst_first_octet = (ntohl(ip_header->DstAddr) >> 24) & 0xFF;
                BOOL is_loopback_to_loopback = (src_first_octet == 127 && dst_first_octet == 127);

                if (is_loopback_to_loopback)
                {
                    log_message("[PACKET] Loopback redirect: 127.x.x.x:%d -> 127.x.x.x:%d (relay port %d)",
                        ntohs(tcp_header->SrcPort), orig_dest_port, g_local_relay_port);
                }
                else
                {
                    UINT32 temp_addr = ip_header->DstAddr;
                    ip_header->DstAddr = ip_header->SrcAddr;
                    ip_header->SrcAddr = temp_addr;
                    addr.Outbound = FALSE;
                }
                }
            }
        }
        else
        {
            if (tcp_header->DstPort != htons(g_local_relay_port))
            {
                WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr);
                continue;
            }
        }

        WinDivertHelperCalcChecksums(packet, packet_len, &addr, 0);
        if (!WinDivertSend(windivert_handle, packet, packet_len, NULL, &addr))
        {
            log_message("Failed to send packet (%lu)", GetLastError());
        }
    }

    return 0;
}

static void copy_utf8(char *dst, size_t cap, const char *src)
{
    size_t n = strnlen(src, cap - 1);
    if (src[n] != '\0')
        while (n > 0 && ((unsigned char)src[n] & 0xC0) == 0x80) n--;
    memcpy(dst, src, n);
    dst[n] = '\0';
}

PROXYBRIDGE_API UINT32 ProxyBridge_GetFlows(PB_FLOW *out, UINT32 max)
{
    if (out == NULL || max == 0) return 0;
    if (max > PB_FLOWS_MAX) max = PB_FLOWS_MAX;
    UINT32 n = relay_flows_snapshot(out, max);
    if (n < max) n += udp_flows_snapshot(out + n, max - n);

    static struct { DWORD pid; ULONGLONG tick; char name[40]; } cache[64];
    static volatile LONG cache_busy = 0;
    ULONGLONG now = GetTickCount64();
    BOOL have_cache = InterlockedCompareExchange(&cache_busy, 1, 0) == 0;
    for (UINT32 i = 0; i < n; i++)
    {
        PB_FLOW *f = &out[i];
        int slot = (int)(f->pid % 64);
        if (have_cache && cache[slot].pid == f->pid && cache[slot].tick != 0 && now - cache[slot].tick < 10000)
            copy_utf8(f->name, sizeof(f->name), cache[slot].name);
        else
        {
            char full[MAX_PROCESS_NAME], nm[40];
            nm[0] = '\0';
            if (f->pid != 0 && get_process_name_from_pid(f->pid, full, sizeof(full)))
                copy_utf8(nm, sizeof(nm), extract_filename(full));
            copy_utf8(f->name, sizeof(f->name), nm);
            if (have_cache) { cache[slot].pid = f->pid; cache[slot].tick = now; memcpy(cache[slot].name, nm, sizeof(nm)); }
        }

        char dom[256]; dom[0] = '\0';
        BOOL have = f->is_ipv6 ? dns_cache_lookup_v6(f->dest, dom, sizeof(dom)) : dns_cache_lookup(*(UINT32 *)f->dest, dom, sizeof(dom));
        if (have && dom[0] != '\0' && strlen(dom) < sizeof(f->host)) { strcpy_s(f->host, sizeof(f->host), dom); continue; }
        if (f->is_ipv6) { struct in6_addr a6; memcpy(&a6, f->dest, 16); if (!inet_ntop(AF_INET6, &a6, f->host, sizeof(f->host))) f->host[0] = '\0'; }
        else format_ip_address(*(UINT32 *)f->dest, f->host, sizeof(f->host));
    }
    if (have_cache) InterlockedExchange(&cache_busy, 0);
    return n;
}

PROXYBRIDGE_API void ProxyBridge_SetLogEveryConnection(BOOL enable)
{
    g_log_every_connection = enable ? TRUE : FALSE;
    clear_logged_connections();
}

PROXYBRIDGE_API void ProxyBridge_SetEnabled(BOOL enable)
{
    BOOL was = g_proxy_enabled;
    g_proxy_enabled = enable ? TRUE : FALSE;
    if (was != g_proxy_enabled)
        log_message(enable ? "ProxyBridge enabled: rules apply to new connections"
                           : "ProxyBridge paused: new connections go direct (connections already proxied continue)");
}

PROXYBRIDGE_API void ProxyBridge_SetLogCallback(LogCallback callback)
{
    g_log_callback = callback;
}

PROXYBRIDGE_API void ProxyBridge_SetConnectionCallback(ConnectionCallback callback)
{
    g_connection_callback = callback;
}

PROXYBRIDGE_API void ProxyBridge_SetTrafficLoggingEnabled(BOOL enable)
{
    g_traffic_logging_enabled = enable;
    if (!enable)
    {
        clear_logged_connections();
    }
}

PROXYBRIDGE_API void ProxyBridge_ClearConnectionLogs(void)
{
    clear_logged_connections();
    log_message("Connection logs cleared");
}

DWORD WINAPI cleanup_worker(LPVOID arg)
{
    while (running)
    {
        for (int i = 0; i < 300 && running; i++) Sleep(100);
        if (running)
        {
            cleanup_stale_connections();
            cleanup_stale_pid_cache();
            cleanup_stale_dns_cache();
        }
    }
    return 0;
}


static DWORD fw_run(const wchar_t *args, DWORD wait_ms)
{
    wchar_t cmd[1400];
    _snwprintf_s(cmd, 1400, _TRUNCATE, L"netsh.exe advfirewall firewall %s", args);
    STARTUPINFOW si; ZeroMemory(&si, sizeof(si)); si.cb = sizeof(si);
    si.dwFlags = STARTF_USESHOWWINDOW; si.wShowWindow = SW_HIDE;
    PROCESS_INFORMATION pi; ZeroMemory(&pi, sizeof(pi));
    if (!CreateProcessW(NULL, cmd, NULL, NULL, FALSE, CREATE_NO_WINDOW, NULL, NULL, &si, &pi))
        return (DWORD)-1;
    DWORD code = (DWORD)-1;
    if (WaitForSingleObject(pi.hProcess, wait_ms) == WAIT_OBJECT_0) GetExitCodeProcess(pi.hProcess, &code);
    CloseHandle(pi.hThread); CloseHandle(pi.hProcess);
    return code;
}

static HANDLE g_fw_thread = NULL;

static DWORD WINAPI fw_ensure_thread(LPVOID arg)
{
    (void)arg;
    BOOL elevated = FALSE; HANDLE tok = NULL;
    if (OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &tok))
    {
        TOKEN_ELEVATION te; DWORD n = 0;
        if (GetTokenInformation(tok, TokenElevation, &te, sizeof(te), &n)) elevated = te.TokenIsElevated != 0;
        CloseHandle(tok);
    }
    if (!elevated) return 0;

    wchar_t exe[MAX_PATH];
    DWORD n = GetModuleFileNameW(NULL, exe, MAX_PATH);
    if (n == 0 || n >= MAX_PATH) return 0;

    unsigned h = 2166136261u;
    for (const wchar_t *p = exe; *p; p++) { wchar_t c = *p; if (c >= L'A' && c <= L'Z') c += 32; h = (h ^ (unsigned)c) * 16777619u; }
    wchar_t name[96];
    _snwprintf_s(name, 96, _TRUNCATE, L"ProxyBridge relay %08x", h);

    wchar_t args[1300];
    _snwprintf_s(args, 1300, _TRUNCATE, L"show rule name=\"%s\"", name);
    if (fw_run(args, 8000) == 0) return 0;

    _snwprintf_s(args, 1300, _TRUNCATE,
        L"add rule name=\"%s\" dir=in action=allow program=\"%s\" enable=yes profile=any "
        L"description=\"Lets ProxyBridge's local relay receive redirected connections on every network profile (VPN adapters are Public).\"",
        name, exe);
    if (fw_run(args, 15000) == 0)
        log_message("Windows Firewall: added an inbound allow rule for %ls on all network profiles "
                    "(needed for VPN and Public networks)", exe);
    else
        log_message("Windows Firewall: could not add the inbound rule for the relay. If proxying stops working on a "
                    "VPN or Public network, allow %ls through the firewall for all profiles.", exe);
    return 0;
}

PROXYBRIDGE_API BOOL ProxyBridge_Start(void)
{
    char filter[FILTER_BUFFER_SIZE];
    INT16 priority = 123;

    if (running)
        return FALSE;

    InitializeSRWLock(&lock);
    dns_cache_init();
    udp_direct_reset();

    if (g_has_domain_rules)
        flush_dns_resolver_cache();

    running = TRUE;

    relay_pool_start();

    g_fw_thread = CreateThread(NULL, 0, fw_ensure_thread, NULL, 0, NULL);

    proxy_thread = CreateThread(NULL, 1, local_proxy_server, NULL, 0, NULL);
    if (proxy_thread == NULL)
    {
        running = FALSE;
        return FALSE;
    }

    cleanup_thread = CreateThread(NULL, 1, cleanup_worker, NULL, 0, NULL);
    if (cleanup_thread == NULL)
    {
        running = FALSE;
        WaitForSingleObject(proxy_thread, INFINITE);
        CloseHandle(proxy_thread);
        proxy_thread = NULL;
        return FALSE;
    }

    if (any_socks5_config())
    {
        udp_relay_thread = CreateThread(NULL, 1, udp_relay_server, NULL, 0, NULL);
        if (udp_relay_thread == NULL)
        {
            running = FALSE;
            WaitForSingleObject(cleanup_thread, INFINITE);
            CloseHandle(cleanup_thread);
            cleanup_thread = NULL;
            WaitForSingleObject(proxy_thread, INFINITE);
            CloseHandle(proxy_thread);
            proxy_thread = NULL;
            return FALSE;
        }
    }

    Sleep(500);

    snprintf(filter, sizeof(filter),
        "not impostor and ("
        "(tcp and (outbound or loopback or (tcp.DstPort == %d or tcp.SrcPort == %d))) or "
        "(udp and (outbound or loopback or (udp.DstPort == %d or udp.SrcPort == %d)) and "
            "udp.SrcPort != 67 and udp.DstPort != 67 and udp.SrcPort != 68 and udp.DstPort != 68) or "
        "(udp and not outbound and udp.SrcPort == 53) or "
        "(ipv6 and udp and not outbound and udp.SrcPort == 53) or "
        "(ipv6 and tcp and (outbound or loopback or (tcp.DstPort == %d or tcp.SrcPort == %d))) or "
        "(ipv6 and udp and (outbound or loopback or (udp.DstPort == %d or udp.SrcPort == %d)) and "
            "udp.SrcPort != 546 and udp.DstPort != 546 and udp.SrcPort != 547 and udp.DstPort != 547))",
        g_local_relay_port, g_local_relay_port, LOCAL_UDP_RELAY_PORT, LOCAL_UDP_RELAY_PORT,
        g_local_relay_port, g_local_relay_port, LOCAL_UDP_RELAY_PORT, LOCAL_UDP_RELAY_PORT);

    windivert_handle = WinDivertOpen(filter, WINDIVERT_LAYER_NETWORK, priority, 0);
    if (windivert_handle == INVALID_HANDLE_VALUE)
    {
        DWORD wd_err = GetLastError();
        switch (wd_err)
        {
            case 2:
                log_message("Failed to open WinDivert (%lu): WinDivert64.sys not found - it may have been quarantined or deleted by antivirus. Whitelist WinDivert64.sys and ProxyBridgeCore.dll in your AV and reinstall.", wd_err);
                break;
            case 5:
                log_message("Failed to open WinDivert (%lu): Access denied - make sure ProxyBridge is running as Administrator.", wd_err);
                break;
            case 577:
                log_message("Failed to open WinDivert (%lu): Driver signature verification failed - WinDivert64.sys may have been modified or blocked by security software. Reinstall ProxyBridge.", wd_err);
                break;
            case 1058:
                log_message("Failed to open WinDivert (%lu): A stale WinDivert driver entry from a previous install is marked disabled. Reinstall ProxyBridge to fix it, or manually delete the registry key: HKLM\\SYSTEM\\CurrentControlSet\\Services\\WinDivert", wd_err);
                break;
            case 1275:
                log_message("Failed to open WinDivert (%lu): WinDivert64.sys is blocked by Windows security policy or antivirus (BYOVD protection). Whitelist WinDivert64.sys in your security software.", wd_err);
                break;
            default:
                log_message("Failed to open WinDivert (%lu): Ensure ProxyBridge is installed correctly and running as Administrator.", wd_err);
                break;
        }
        running = FALSE;
        WaitForSingleObject(proxy_thread, INFINITE);
        CloseHandle(proxy_thread);
        proxy_thread = NULL;
        return FALSE;
    }

    sockmap_start();

    WinDivertSetParam(windivert_handle, WINDIVERT_PARAM_QUEUE_LENGTH, 16384);
    WinDivertSetParam(windivert_handle, WINDIVERT_PARAM_QUEUE_TIME, 2000);
    WinDivertSetParam(windivert_handle, WINDIVERT_PARAM_QUEUE_SIZE, 33553920);

    for (int i = 0; i < NUM_PACKET_THREADS; i++)
    {
        packet_thread[i] = CreateThread(NULL, 0, packet_processor, NULL, 0, NULL);
        if (packet_thread[i] == NULL)
        {
            running = FALSE;
            for (int j = 0; j < i; j++)
            {
                if (packet_thread[j] != NULL)
                {
                    WaitForSingleObject(packet_thread[j], 5000);
                    CloseHandle(packet_thread[j]);
                    packet_thread[j] = NULL;
                }
            }
            WinDivertClose(windivert_handle);
            windivert_handle = INVALID_HANDLE_VALUE;
            WaitForSingleObject(proxy_thread, INFINITE);
            CloseHandle(proxy_thread);
            proxy_thread = NULL;
            return FALSE;
        }
    }

    update_has_active_rules();

    log_message("ProxyBridge started");
    log_message("Local relay: localhost:%d", g_local_relay_port);
    for (int i = 0; i < g_proxy_config_count; i++)
    {
        PROXY_CONFIG *cfg = &g_proxy_configs[i];
        log_message("Proxy config ID %u: %s %s:%u",
            cfg->config_id,
            cfg->type == PROXY_TYPE_HTTP ? "HTTP" : "SOCKS5",
            cfg->host, cfg->port);
    }
    if (g_proxy_config_count == 0)
        log_message("Warning: No proxy configs configured");

    int rule_count = 0;
    PROCESS_RULE *rule = rules_list;
    while (rule != NULL)
    {
        const char *action_str = (rule->action == RULE_ACTION_PROXY) ? "PROXY" :
                                 (rule->action == RULE_ACTION_BLOCK) ? "BLOCK" : "DIRECT";
        log_message("Rule: %s -> %s", rule->process_name, action_str);
        rule_count++;
        rule = rule->next;
    }
    if (rule_count == 0)
        log_message("No rules configured - all traffic will be direct");

    return TRUE;
}

PROXYBRIDGE_API BOOL ProxyBridge_Stop(void)
{
    if (!running)
        return FALSE;

    running = FALSE;

    sockmap_stop();

    if (windivert_handle != INVALID_HANDLE_VALUE)
    {
        WinDivertShutdown(windivert_handle, WINDIVERT_SHUTDOWN_BOTH);
        WinDivertClose(windivert_handle);
        windivert_handle = INVALID_HANDLE_VALUE;
    }

    for (int i = 0; i < NUM_PACKET_THREADS; i++)
    {
        if (packet_thread[i] != NULL)
        {
            WaitForSingleObject(packet_thread[i], 8000);
            CloseHandle(packet_thread[i]);
            packet_thread[i] = NULL;
        }
    }

    if (proxy_thread != NULL)
    {
        WaitForSingleObject(proxy_thread, 8000);
        CloseHandle(proxy_thread);
        proxy_thread = NULL;
    }

    if (cleanup_thread != NULL)
    {
        WaitForSingleObject(cleanup_thread, 8000);
        CloseHandle(cleanup_thread);
        cleanup_thread = NULL;
    }

    if (udp_relay_thread != NULL)
    {
        WaitForSingleObject(udp_relay_thread, 8000);
        CloseHandle(udp_relay_thread);
        udp_relay_thread = NULL;
    }

    for (int i = 0; i < 700 && g_handler_threads > 0; i++) Sleep(50);
    if (g_handler_threads > 0) log_message("Stop: %ld connection thread(s) still running", (long)g_handler_threads);

    if (g_fw_thread != NULL)
    {
        WaitForSingleObject(g_fw_thread, 20000);
        CloseHandle(g_fw_thread);
        g_fw_thread = NULL;
    }

    relay_pool_stop();

    AcquireSRWLockExclusive(&lock);
    for (int i = 0; i < CONNECTION_HASH_SIZE; i++)
    {
        while (connection_hash_table[i] != NULL)
        {
            CONNECTION_INFO *to_free = connection_hash_table[i];
            connection_hash_table[i] = connection_hash_table[i]->next;
            free(to_free);
        }
    }
    memset(connection_rev_table, 0, sizeof(connection_rev_table));
    ReleaseSRWLockExclusive(&lock);

    clear_logged_connections();

    clear_pid_cache();

    free(g_pidtbl_buf);
    g_pidtbl_buf = NULL;
    g_pidtbl_cap = 0;

    memset((void*)port_decided_bitmap, 0, sizeof(port_decided_bitmap));
    memset((void*)port_direct_bitmap,  0, sizeof(port_direct_bitmap));

    log_message("ProxyBridge stopped");

    return TRUE;
}

BOOL WINAPI DllMain(HINSTANCE hinstDLL, DWORD fdwReason, LPVOID lpReserved)
{
    switch (fdwReason)
    {
        case DLL_PROCESS_ATTACH:
        {
            g_current_process_id = GetCurrentProcessId();
            WSADATA wsa;
            WSAStartup(MAKEWORD(2, 2), &wsa);
            break;
        }
        case DLL_PROCESS_DETACH:
            WSACleanup();
            if (running)
                ProxyBridge_Stop();
            for (int i = 0; i < g_proxy_config_count; i++)
            {
                PROXY_CONFIG *cfg = &g_proxy_configs[i];
                if (cfg->udp_tcp_ctrl != INVALID_SOCKET)  { closesocket(cfg->udp_tcp_ctrl);  cfg->udp_tcp_ctrl  = INVALID_SOCKET; }
                if (cfg->udp_send_sock != INVALID_SOCKET) { closesocket(cfg->udp_send_sock); cfg->udp_send_sock = INVALID_SOCKET; }
            }
            AcquireSRWLockExclusive(&g_rules_lock);
            while (rules_list != NULL)
            {
                PROCESS_RULE *to_free = rules_list;
                rules_list = rules_list->next;

                if (to_free->target_hosts != NULL)
                    free(to_free->target_hosts);
                if (to_free->target_ports != NULL)
                    free(to_free->target_ports);
                if (to_free->target_domains != NULL)
                    free(to_free->target_domains);

                free(to_free);
            }
            ReleaseSRWLockExclusive(&g_rules_lock);
            break;
    }
    return TRUE;
}

