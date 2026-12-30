#include "cursor_sample.h"

#include <cwchar>
#include <mutex>
#include <string>

#include <windows.h>

namespace windowrec {
namespace {

using CursorSampleFn = int (*)(const char* path, double timeSec, int autoHide, double* outX,
                               double* outY, double* outOpacity);

void ResolveAnchor() {}

CursorSampleFn ResolveCursorSample() {
    static CursorSampleFn fn = nullptr;
    static std::once_flag once;
    std::call_once(once, [] {
        wchar_t dllPath[MAX_PATH] = {0};
        const DWORD envLen =
            GetEnvironmentVariableW(L"WINDOWREC_GO_BRIDGE_DLL", dllPath, MAX_PATH);
        if (envLen == 0 || envLen >= MAX_PATH) {
            HMODULE self = nullptr;
            if (GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
                                       GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                                   reinterpret_cast<LPCWSTR>(&ResolveAnchor), &self) &&
                self) {
                wchar_t selfPath[MAX_PATH] = {0};
                if (GetModuleFileNameW(self, selfPath, MAX_PATH) > 0) {
                    std::wstring path(selfPath);
                    const size_t slash = path.find_last_of(L"\\/");
                    if (slash != std::wstring::npos) {
                        path = path.substr(0, slash + 1) + L"windowrec_go_bridge.dll";
                        std::wcsncpy(dllPath, path.c_str(), MAX_PATH - 1);
                        dllPath[MAX_PATH - 1] = 0;
                    }
                }
            }
        }
        if (!dllPath[0]) return;
        HMODULE module = LoadLibraryW(dllPath);
        if (module) {
            fn = reinterpret_cast<CursorSampleFn>(
                GetProcAddress(module, "WindowrecCursorSample"));
        }
    });
    return fn;
}

} // namespace

bool SampleCursor(const std::string& path, double timeSec, bool autoHide, float* outX,
                  float* outY, float* outOpacity) {
    CursorSampleFn fn = ResolveCursorSample();
    if (!fn || path.empty()) return false;
    double x = 0.0, y = 0.0, opacity = 0.0;
    if (fn(path.c_str(), timeSec, autoHide ? 1 : 0, &x, &y, &opacity) != 1) return false;
    if (outX) *outX = static_cast<float>(x);
    if (outY) *outY = static_cast<float>(y);
    if (outOpacity) *outOpacity = static_cast<float>(opacity);
    return true;
}

} // namespace windowrec
