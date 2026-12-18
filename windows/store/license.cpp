// SPDX-License-Identifier: AGPL-3.0-or-later

#include <windows.h>
#include <shobjidl.h>
#include <roapi.h>
#include <winrt/Windows.ApplicationModel.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Services.Store.h>
#include <chrono>
#include <thread>

static BOOL CALLBACK findWindow(HWND hwnd, LPARAM data) {
    DWORD pid = 0;
    GetWindowThreadProcessId(hwnd, &pid);
    if (pid != GetCurrentProcessId() || GetWindow(hwnd, GW_OWNER) || !IsWindowVisible(hwnd)) return TRUE;
    *reinterpret_cast<HWND*>(data) = hwnd;
    return FALSE;
}

static int64_t queryLicense() {
    using namespace winrt::Windows;
    if (!ApplicationModel::Package::Current()) return -1;
    auto context = Services::Store::StoreContext::GetDefault();
    HWND owner = nullptr;
    EnumWindows(findWindow, reinterpret_cast<LPARAM>(&owner));
    if (owner) winrt::check_hresult(context.as<IInitializeWithWindow>()->Initialize(owner));
    auto op = context.GetAppLicenseAsync();
    if (op.wait_for(std::chrono::seconds(10)) != Foundation::AsyncStatus::Completed) {
        op.Cancel();
        return -1;
    }
    auto license = op.GetResults();
    if (!license || !license.IsActive()) return 0;
    if (!license.IsTrial()) return 1;
    return winrt::clock::to_time_t(license.ExpirationDate());
}

extern "C" __declspec(dllexport) int64_t WINAPI ReadStoreLicense() noexcept {
    int64_t result = -1;
    try {
        // Go may call from a thread already initialized for the WebView's STA.
        std::thread worker([&] {
            if (FAILED(RoInitialize(RO_INIT_MULTITHREADED))) return;
            try { result = queryLicense(); } catch (...) { result = -1; }
            RoUninitialize();
        });
        worker.join();
    } catch (...) { return -1; }
    return result;
}
