#include <windows.h>

#include "napi_min.h"

#include <algorithm>
#include <atomic>
#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <cwchar>
#include <ctime>
#include <memory>
#include <mutex>
#include <stdexcept>
#include <string>
#include <unordered_map>
#include <vector>

#include "cursor_sample.h"
#include "d3d_windows.h"
#include "live_state.h"
#include "live_view.h"
#include "segmentation.h"

#ifdef WINDOWREC_BRIDGE_FFMPEG
#include "annotation_text.h"
#include "audio_decode.h"
#include "audio_filter.h"
#include "audio_loudness.h"
#include "jpeg_encode.h"
#include "mp4_export.h"
#include "remux.h"
#include "text_windows.h"
#endif

extern "C" __declspec(dllexport) napi_value napi_register_module_v1(napi_env env,
                                                                    napi_value exports);

namespace {

using GoVersionFn = int (*)();
using GoGifStartFn = int (*)(const char* outPath, int width, int height, int fps, int loopCount,
                             int dither);
using GoGifAddFrameFn = int (*)(int id, const uint8_t* rgba, int length);
using GoGifFinishFn = int (*)(int id, uint64_t* frames, uint64_t* fileBytes);
using GoGifAbortFn = void (*)(int id);
using GoGifLastErrorFn = const char* (*)();
using GoCheckShaderFn = char* (*)(const char* code, const char* paramsJson, int image);
using GoFreeStringFn = void (*)(char* text);

struct NapiApi {
    napi_create_function_fn createFunction = nullptr;
    napi_set_named_property_fn setNamedProperty = nullptr;
    napi_create_string_utf8_fn createStringUtf8 = nullptr;
    napi_create_int32_fn createInt32 = nullptr;
    napi_get_boolean_fn getBoolean = nullptr;
    napi_create_external_fn createExternal = nullptr;
    napi_get_value_external_fn getValueExternal = nullptr;
    napi_get_cb_info_fn getCbInfo = nullptr;
    napi_create_promise_fn createPromise = nullptr;
    napi_resolve_deferred_fn resolveDeferred = nullptr;
    napi_reject_deferred_fn rejectDeferred = nullptr;
    napi_create_error_fn createError = nullptr;
    napi_create_async_work_fn createAsyncWork = nullptr;
    napi_queue_async_work_fn queueAsyncWork = nullptr;
    napi_delete_async_work_fn deleteAsyncWork = nullptr;
    napi_create_double_fn createDouble = nullptr;
    napi_create_object_fn createObject = nullptr;
    napi_get_value_string_utf8_fn getValueString = nullptr;
    napi_get_value_double_fn getValueDouble = nullptr;
    napi_get_value_int64_fn getValueInt64 = nullptr;
    napi_get_value_bool_fn getValueBool = nullptr;
    napi_create_buffer_fn createBuffer = nullptr;
    napi_get_null_fn getNull = nullptr;
    napi_get_named_property_fn getNamedProperty = nullptr;
    napi_get_array_length_fn getArrayLength = nullptr;
    napi_get_element_fn getElement = nullptr;
    napi_create_array_fn createArray = nullptr;
    napi_set_element_fn setElement = nullptr;
    napi_create_threadsafe_function_fn createTsfn = nullptr;
    napi_call_threadsafe_function_fn callTsfn = nullptr;
    napi_release_threadsafe_function_fn releaseTsfn = nullptr;
    napi_get_undefined_fn getUndefined = nullptr;
    napi_call_function_fn callFunction = nullptr;
    napi_get_buffer_info_fn getBufferInfo = nullptr;
    bool loaded = false;
    std::mutex mutex;
};

NapiApi& api() {
    static NapiApi instance;
    return instance;
}

template <typename T>
T Resolve(const char* name) {
    return reinterpret_cast<T>(GetProcAddress(GetModuleHandleW(nullptr), name));
}

bool EnsureNapi() {
    auto& a = api();
    std::lock_guard<std::mutex> lock(a.mutex);
    if (a.loaded) return true;
    a.createFunction = Resolve<napi_create_function_fn>("napi_create_function");
    a.setNamedProperty = Resolve<napi_set_named_property_fn>("napi_set_named_property");
    a.createStringUtf8 = Resolve<napi_create_string_utf8_fn>("napi_create_string_utf8");
    a.createInt32 = Resolve<napi_create_int32_fn>("napi_create_int32");
    a.getBoolean = Resolve<napi_get_boolean_fn>("napi_get_boolean");
    a.createExternal = Resolve<napi_create_external_fn>("napi_create_external");
    a.getValueExternal = Resolve<napi_get_value_external_fn>("napi_get_value_external");
    a.getCbInfo = Resolve<napi_get_cb_info_fn>("napi_get_cb_info");
    a.createPromise = Resolve<napi_create_promise_fn>("napi_create_promise");
    a.resolveDeferred = Resolve<napi_resolve_deferred_fn>("napi_resolve_deferred");
    a.rejectDeferred = Resolve<napi_reject_deferred_fn>("napi_reject_deferred");
    a.createError = Resolve<napi_create_error_fn>("napi_create_error");
    a.createAsyncWork = Resolve<napi_create_async_work_fn>("napi_create_async_work");
    a.queueAsyncWork = Resolve<napi_queue_async_work_fn>("napi_queue_async_work");
    a.deleteAsyncWork = Resolve<napi_delete_async_work_fn>("napi_delete_async_work");
    a.createDouble = Resolve<napi_create_double_fn>("napi_create_double");
    a.createObject = Resolve<napi_create_object_fn>("napi_create_object");
    a.getValueString = Resolve<napi_get_value_string_utf8_fn>("napi_get_value_string_utf8");
    a.getValueDouble = Resolve<napi_get_value_double_fn>("napi_get_value_double");
    a.getValueInt64 = Resolve<napi_get_value_int64_fn>("napi_get_value_int64");
    a.getValueBool = Resolve<napi_get_value_bool_fn>("napi_get_value_bool");
    a.createBuffer = Resolve<napi_create_buffer_fn>("napi_create_buffer");
    a.getNull = Resolve<napi_get_null_fn>("napi_get_null");
    a.getNamedProperty = Resolve<napi_get_named_property_fn>("napi_get_named_property");
    a.getArrayLength = Resolve<napi_get_array_length_fn>("napi_get_array_length");
    a.getElement = Resolve<napi_get_element_fn>("napi_get_element");
    a.createArray = Resolve<napi_create_array_fn>("napi_create_array");
    a.setElement = Resolve<napi_set_element_fn>("napi_set_element");
    a.createTsfn = Resolve<napi_create_threadsafe_function_fn>("napi_create_threadsafe_function");
    a.callTsfn = Resolve<napi_call_threadsafe_function_fn>("napi_call_threadsafe_function");
    a.releaseTsfn = Resolve<napi_release_threadsafe_function_fn>("napi_release_threadsafe_function");
    a.getUndefined = Resolve<napi_get_undefined_fn>("napi_get_undefined");
    a.callFunction = Resolve<napi_call_function_fn>("napi_call_function");
    a.getBufferInfo = Resolve<napi_get_buffer_info_fn>("napi_get_buffer_info");
    a.loaded = a.createFunction && a.setNamedProperty && a.createStringUtf8 && a.createInt32;
    return a.loaded;
}

struct GoBridge {
    HMODULE module = nullptr;
    GoVersionFn version = nullptr;
    GoGifStartFn gifStart = nullptr;
    GoGifAddFrameFn gifAddFrame = nullptr;
    GoGifFinishFn gifFinish = nullptr;
    GoGifAbortFn gifAbort = nullptr;
    GoGifLastErrorFn gifLastError = nullptr;
    GoCheckShaderFn checkShader = nullptr;
    GoFreeStringFn freeString = nullptr;
};

GoBridge& goBridge() {
    static GoBridge bridge;
    static std::once_flag once;
    std::call_once(once, [] {
        wchar_t dllPath[MAX_PATH] = {0};
        const DWORD envLen = GetEnvironmentVariableW(L"WINDOWREC_GO_BRIDGE_DLL", dllPath, MAX_PATH);
        if (envLen == 0 || envLen >= MAX_PATH) {
            HMODULE self = nullptr;
            if (GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
                                       GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                                   reinterpret_cast<LPCWSTR>(&napi_register_module_v1), &self) &&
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
        if (dllPath[0]) {
            bridge.module = LoadLibraryW(dllPath);
            if (bridge.module) {
                bridge.version =
                    reinterpret_cast<GoVersionFn>(GetProcAddress(bridge.module, "WindowrecBridgeVersion"));
                bridge.gifStart = reinterpret_cast<GoGifStartFn>(
                    GetProcAddress(bridge.module, "WindowrecGifStart"));
                bridge.gifAddFrame = reinterpret_cast<GoGifAddFrameFn>(
                    GetProcAddress(bridge.module, "WindowrecGifAddFrame"));
                bridge.gifFinish = reinterpret_cast<GoGifFinishFn>(
                    GetProcAddress(bridge.module, "WindowrecGifFinish"));
                bridge.gifAbort = reinterpret_cast<GoGifAbortFn>(
                    GetProcAddress(bridge.module, "WindowrecGifAbort"));
                bridge.gifLastError = reinterpret_cast<GoGifLastErrorFn>(
                    GetProcAddress(bridge.module, "WindowrecGifLastError"));
                bridge.checkShader = reinterpret_cast<GoCheckShaderFn>(
                    GetProcAddress(bridge.module, "WindowrecCheckShaderEffect"));
                bridge.freeString = reinterpret_cast<GoFreeStringFn>(
                    GetProcAddress(bridge.module, "WindowrecFreeString"));
            }
        }
    });
    return bridge;
}

napi_value GoBridgeVersion(napi_env env, napi_callback_info) {
    int32_t value = 0;
    auto& b = goBridge();
    if (b.version) value = b.version();
    napi_value result = nullptr;
    api().createInt32(env, value, &result);
    return result;
}

napi_value GoBridgeLoaded(napi_env env, napi_callback_info) {
    napi_value result = nullptr;
    api().getBoolean(env, goBridge().module != nullptr, &result);
    return result;
}

napi_value ProbeBackend(napi_env env, napi_callback_info) {
    std::string backend = "none";
    const auto probe = windowrec::Gpu::Probe();
    if (probe) backend = *probe == windowrec::Backend::Hardware ? "hardware" : "cpu";
    napi_value result = nullptr;
    api().createStringUtf8(env, backend.c_str(), backend.size(), &result);
    return result;
}

napi_value SegmentationRuntimeAvailable(napi_env env, napi_callback_info) {
    bool available = false;
    const wchar_t* path = _wgetenv(L"ORT_DYLIB_PATH");
    if (path && *path) {
        const DWORD attrs = GetFileAttributesW(path);
        available = attrs != INVALID_FILE_ATTRIBUTES && (attrs & FILE_ATTRIBUTE_DIRECTORY) == 0;
    }
    napi_value result = nullptr;
    api().getBoolean(env, available, &result);
    return result;
}

struct ExportControlBox {
    enum State : int { Running = 0, Cancelled = 1, Committed = 2 };
    std::atomic<int> state{Running};

    // False means publication has already won the race; repeated cancellation
    // of the same pending job is harmless and returns true.
    bool Cancel() {
        int expected = Running;
        if (state.compare_exchange_strong(expected, Cancelled)) return true;
        return state.load() == Cancelled;
    }
};

void FinalizeExportControl(napi_env, void* data, void*) {
    delete static_cast<ExportControlBox*>(data);
}

napi_value CreateExportControl(napi_env env, napi_callback_info) {
    auto* box = new ExportControlBox();
    napi_value result = nullptr;
    if (!api().createExternal || api().createExternal(env, box, FinalizeExportControl, nullptr,
                                                      &result) != 0 ||
        !result) {
        delete box;
        return nullptr;
    }
    return result;
}

napi_value CancelExportControl(napi_env env, napi_callback_info info) {
    napi_value argv[1] = {nullptr};
    size_t argc = 1;
    bool cancelled = false;
    if (api().getCbInfo && api().getValueExternal &&
        api().getCbInfo(env, info, &argc, argv, nullptr, nullptr) == 0 && argc >= 1) {
        void* ptr = nullptr;
        if (api().getValueExternal(env, argv[0], &ptr) == 0 && ptr) {
            cancelled = static_cast<ExportControlBox*>(ptr)->Cancel();
        }
    }
    napi_value result = nullptr;
    api().getBoolean(env, cancelled, &result);
    return result;
}

std::string ReadStringArg(napi_env env, napi_value value) {
    if (!api().getValueString || !value) return {};
    size_t len = 0;
    if (api().getValueString(env, value, nullptr, 0, &len) != 0) return {};
    std::string out(len + 1, '\0');
    size_t copied = 0;
    if (api().getValueString(env, value, out.data(), out.size(), &copied) != 0) return {};
    out.resize(copied);
    return out;
}

int64_t IntArg(napi_env env, napi_value value, int64_t fallback);

struct ViewRegistry {
    std::mutex mutex;
    std::unordered_map<int32_t, std::unique_ptr<windowrec::LiveView>> views;
    int32_t nextId = 1;
};

ViewRegistry& Views() {
    static ViewRegistry registry;
    return registry;
}

windowrec::LiveView* FindView(int32_t id) {
    ViewRegistry& registry = Views();
    std::lock_guard<std::mutex> lock(registry.mutex);
    const auto found = registry.views.find(id);
    return found == registry.views.end() ? nullptr : found->second.get();
}

windowrec::LiveState* StateArg(napi_env env, napi_value value) {
    const int32_t id = static_cast<int32_t>(IntArg(env, value, 0));
    windowrec::LiveView* view = FindView(id);
    return view ? &view->State() : nullptr;
}

napi_value NamedProp(napi_env env, napi_value object, const char* key) {
    napi_value out = nullptr;
    if (object && api().getNamedProperty) api().getNamedProperty(env, object, key, &out);
    return out;
}

bool BoolArg(napi_env env, napi_value value, bool fallback = false) {
    bool out = fallback;
    if (!value || !api().getValueBool || api().getValueBool(env, value, &out) != 0) return fallback;
    return out;
}

double DoubleArg(napi_env env, napi_value value, double fallback = 0.0) {
    double out = fallback;
    if (!value || !api().getValueDouble || api().getValueDouble(env, value, &out) != 0)
        return fallback;
    return out;
}

int64_t IntArg(napi_env env, napi_value value, int64_t fallback = 0) {
    int64_t out = fallback;
    if (!value || !api().getValueInt64 || api().getValueInt64(env, value, &out) != 0)
        return fallback;
    return out;
}

napi_value BoolValue(napi_env env, bool value) {
    napi_value out = nullptr;
    api().getBoolean(env, value, &out);
    return out;
}

napi_value NullValue(napi_env env) {
    napi_value out = nullptr;
    if (api().getNull) api().getNull(env, &out);
    return out;
}

napi_value CreateView(napi_env env, napi_callback_info info) {
    napi_value argv[4] = {nullptr, nullptr, nullptr, nullptr};
    size_t argc = 4;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    napi_value rect = argc >= 1 ? argv[0] : nullptr;
    const uint32_t width = static_cast<uint32_t>(
        std::max<int64_t>(1, IntArg(env, NamedProp(env, rect, "width"), 1)));
    const uint32_t height = static_cast<uint32_t>(
        std::max<int64_t>(1, IntArg(env, NamedProp(env, rect, "height"), 1)));
    const std::string screen = ReadStringArg(env, argc >= 2 ? argv[1] : nullptr);
    const std::string webcam = ReadStringArg(env, argc >= 3 ? argv[2] : nullptr);
    const std::string cursor = ReadStringArg(env, argc >= 4 ? argv[3] : nullptr);
    auto view = std::make_unique<windowrec::LiveView>(width, height, screen, webcam, cursor);
    ViewRegistry& registry = Views();
    int32_t id = 0;
    {
        std::lock_guard<std::mutex> lock(registry.mutex);
        id = registry.nextId++;
        registry.views.emplace(id, std::move(view));
    }
    napi_value out = nullptr;
    api().createInt32(env, id, &out);
    return out;
}

napi_value DestroyView(napi_env env, napi_callback_info info) {
    napi_value argv[1] = {nullptr};
    size_t argc = 1;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    const int32_t id = static_cast<int32_t>(IntArg(env, argc >= 1 ? argv[0] : nullptr, 0));
    std::unique_ptr<windowrec::LiveView> doomed;
    {
        ViewRegistry& registry = Views();
        std::lock_guard<std::mutex> lock(registry.mutex);
        const auto found = registry.views.find(id);
        if (found != registry.views.end()) {
            doomed = std::move(found->second);
            registry.views.erase(found);
        }
    }
    if (doomed) doomed->Stop();
    return NullValue(env);
}

napi_value SetRect(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return NullValue(env);
    napi_value rect = argc >= 2 ? argv[1] : nullptr;
    state->SetRect(static_cast<uint32_t>(
                       std::max<int64_t>(1, IntArg(env, NamedProp(env, rect, "width"), 1))),
                   static_cast<uint32_t>(
                       std::max<int64_t>(1, IntArg(env, NamedProp(env, rect, "height"), 1))));
    return NullValue(env);
}

napi_value SetPlaying(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return NullValue(env);
    state->SetPlaying(BoolArg(env, argc >= 2 ? argv[1] : nullptr));
    return NullValue(env);
}

napi_value PresentTime(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return NullValue(env);
    state->SetTime(DoubleArg(env, argc >= 2 ? argv[1] : nullptr));
    return NullValue(env);
}

napi_value SetScene(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return NullValue(env);
    state->SetSceneJson(ReadStringArg(env, argc >= 2 ? argv[1] : nullptr));
    return NullValue(env);
}

napi_value SetActiveClip(napi_env env, napi_callback_info info) {
    napi_value argv[6] = {nullptr, nullptr, nullptr, nullptr, nullptr, nullptr};
    size_t argc = 6;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return BoolValue(env, false);
    state->SetActiveClip(ReadStringArg(env, argc >= 2 ? argv[1] : nullptr),
                         ReadStringArg(env, argc >= 3 ? argv[2] : nullptr),
                         DoubleArg(env, argc >= 4 ? argv[3] : nullptr),
                         static_cast<uint32_t>(std::max<int64_t>(0, IntArg(env, argc >= 5 ? argv[4] : nullptr))),
                         DoubleArg(env, argc >= 6 ? argv[5] : nullptr));
    return BoolValue(env, true);
}

napi_value SetParam(napi_env env, napi_callback_info info) {
    napi_value argv[3] = {nullptr, nullptr, nullptr};
    size_t argc = 3;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return BoolValue(env, false);
    const std::string key = ReadStringArg(env, argc >= 2 ? argv[1] : nullptr);
    napi_value value = argc >= 3 ? argv[2] : nullptr;
    if (key == "webcamMirror" || key == "cursorShow" || key == "cursorAutoHide" ||
        key == "cursorModel3d") {
        state->SetParamBool(key, BoolArg(env, value));
        return BoolValue(env, true);
    }
    if (key == "shadow" || key == "roundness" || key == "motionBlur" || key == "padding" ||
        key == "backgroundBlur" || key == "webcamSize" || key == "cursorSize" ||
        key == "cursorClickBounce" || key == "cursorSmoothing" || key == "cursorMotionBlur") {
        state->SetParamNum(key, DoubleArg(env, value));
        return BoolValue(env, true);
    }
    if (key == "backgroundColor" || key == "webcamShape") {
        state->SetParamStr(key, ReadStringArg(env, value));
        return BoolValue(env, true);
    }
    return BoolValue(env, false);
}

napi_value ReadFrame(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return NullValue(env);
    const uint64_t sinceGen = static_cast<uint64_t>(std::max<int64_t>(0, IntArg(env, argc >= 2 ? argv[1] : nullptr)));
    auto frame = state->LatestFrameSince(sinceGen);
    if (!frame) return NullValue(env);
    napi_value obj = nullptr;
    api().createObject(env, &obj);
    if (!obj) return NullValue(env);
    napi_value gen = nullptr, width = nullptr, height = nullptr, buffer = nullptr;
    api().createDouble(env, static_cast<double>(frame->gen), &gen);
    api().createInt32(env, static_cast<int32_t>(frame->width), &width);
    api().createInt32(env, static_cast<int32_t>(frame->height), &height);
    void* data = nullptr;
    if (api().createBuffer && api().createBuffer(env, frame->rgba.size(), &data, &buffer) == 0 &&
        buffer) {
        if (data && !frame->rgba.empty()) memcpy(data, frame->rgba.data(), frame->rgba.size());
    } else {
        buffer = nullptr;
    }
    if (gen) api().setNamedProperty(env, obj, "gen", gen);
    if (width) api().setNamedProperty(env, obj, "width", width);
    if (height) api().setNamedProperty(env, obj, "height", height);
    if (buffer) api().setNamedProperty(env, obj, "data", buffer);
    return obj;
}

napi_value SetSharedFrames(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return BoolValue(env, false);
    const bool allowed = windowrec::Gpu::Probe() == windowrec::Backend::Hardware;
    return BoolValue(env,
                     state->SetSharedFrames(BoolArg(env, argc >= 2 ? argv[1] : nullptr) && allowed));
}

napi_value ReadSharedFrame(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return NullValue(env);
    const uint64_t sinceGen = static_cast<uint64_t>(std::max<int64_t>(0, IntArg(env, argc >= 2 ? argv[1] : nullptr)));
    auto frame = state->TakeSharedFrame(sinceGen);
    if (!frame) return NullValue(env);
    napi_value obj = nullptr;
    api().createObject(env, &obj);
    if (!obj) return NullValue(env);
    napi_value gen = nullptr, slot = nullptr, handle = nullptr, width = nullptr, height = nullptr,
               clip = nullptr, source = nullptr;
    api().createDouble(env, static_cast<double>(frame->gen), &gen);
    api().createInt32(env, static_cast<int32_t>(frame->slot), &slot);
    void* handleData = nullptr;
    if (api().createBuffer &&
        api().createBuffer(env, sizeof(uint64_t), &handleData, &handle) == 0 && handle) {
        if (handleData) memcpy(handleData, &frame->handle, sizeof(uint64_t));
    } else {
        handle = nullptr;
    }
    api().createInt32(env, static_cast<int32_t>(frame->width), &width);
    api().createInt32(env, static_cast<int32_t>(frame->height), &height);
    api().createInt32(env, static_cast<int32_t>(frame->clipIndex), &clip);
    api().createDouble(env, frame->sourceTimeSec, &source);
    if (gen) api().setNamedProperty(env, obj, "gen", gen);
    if (slot) api().setNamedProperty(env, obj, "slot", slot);
    if (handle) api().setNamedProperty(env, obj, "handle", handle);
    if (width) api().setNamedProperty(env, obj, "width", width);
    if (height) api().setNamedProperty(env, obj, "height", height);
    if (clip) api().setNamedProperty(env, obj, "clipIndex", clip);
    if (source) api().setNamedProperty(env, obj, "sourceTimeSec", source);
    return obj;
}

napi_value ReleaseSharedFrame(napi_env env, napi_callback_info info) {
    napi_value argv[3] = {nullptr, nullptr, nullptr};
    size_t argc = 3;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return BoolValue(env, false);
    state->ReleaseSharedFrame(
        static_cast<uint32_t>(std::max<int64_t>(0, IntArg(env, argc >= 2 ? argv[1] : nullptr))),
        static_cast<uint64_t>(std::max<int64_t>(0, IntArg(env, argc >= 3 ? argv[2] : nullptr))));
    return BoolValue(env, true);
}

napi_value FatalError(napi_env env, napi_callback_info info) {
    napi_value argv[1] = {nullptr};
    size_t argc = 1;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    auto* state = StateArg(env, argc >= 1 ? argv[0] : nullptr);
    if (!state) return NullValue(env);
    auto err = state->FatalError();
    if (!err) return NullValue(env);
    napi_value out = nullptr;
    api().createStringUtf8(env, err->c_str(), err->size(), &out);
    return out;
}

#ifdef WINDOWREC_BRIDGE_FFMPEG
struct AsyncOp {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    std::string error;
    bool failed = false;
};

void RejectAsync(napi_env env, napi_deferred deferred, const std::string& message) {
    napi_value msg = nullptr;
    api().createStringUtf8(env, message.c_str(), message.size(), &msg);
    napi_value err = nullptr;
    if (api().createError && msg && api().createError(env, nullptr, msg, &err) == 0 && err)
        api().rejectDeferred(env, deferred, err);
}

struct LoudnessWork : AsyncOp {
    std::string path;
    double gain = 0.0;
};

void LoudnessExecute(napi_env, void* raw) {
    auto* w = static_cast<LoudnessWork*>(raw);
    try {
        w->gain = static_cast<double>(windowrec::LoudnessGainDb(w->path));
    } catch (const std::exception& e) {
        w->failed = true;
        w->error = e.what();
    } catch (...) {
        w->failed = true;
        w->error = "loudness measurement failed";
    }
}

void LoudnessComplete(napi_env env, napi_status, void* raw) {
    auto* w = static_cast<LoudnessWork*>(raw);
    if (w->failed) {
        RejectAsync(env, w->deferred, w->error);
    } else {
        napi_value value = nullptr;
        api().createDouble(env, w->gain, &value);
        api().resolveDeferred(env, w->deferred, value);
    }
    api().deleteAsyncWork(env, w->work);
    delete w;
}

napi_value LoudnessGainDbExport(napi_env env, napi_callback_info info) {
    napi_value argv[1] = {nullptr};
    size_t argc = 1;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    napi_value promise = nullptr;
    napi_deferred deferred = nullptr;
    if (!api().createPromise || api().createPromise(env, &deferred, &promise) != 0) return nullptr;
    auto* work = new LoudnessWork();
    work->deferred = deferred;
    if (argc >= 1) work->path = ReadStringArg(env, argv[0]);
    napi_value name = nullptr;
    api().createStringUtf8(env, "windowrecLoudnessGainDb", kNodeApiAutoLength, &name);
    if (!api().createAsyncWork ||
        api().createAsyncWork(env, nullptr, name, LoudnessExecute, LoudnessComplete, work,
                              &work->work) != 0) {
        RejectAsync(env, deferred, "napi_create_async_work failed");
        delete work;
        return promise;
    }
    api().queueAsyncWork(env, work->work);
    return promise;
}

struct SegmentFrameWork : AsyncOp {
    std::string modelPath;
    std::vector<uint8_t> rgba;
    std::vector<uint8_t> mask;
};

void SegmentFrameExecute(napi_env, void* raw) {
    auto* w = static_cast<SegmentFrameWork*>(raw);
    try {
        std::vector<uint8_t> rgb;
        rgb.reserve((w->rgba.size() / 4) * 3);
        for (size_t i = 0; i + 2 < w->rgba.size(); i += 4) {
            rgb.push_back(w->rgba[i]);
            rgb.push_back(w->rgba[i + 1]);
            rgb.push_back(w->rgba[i + 2]);
        }
        auto segmenter = windowrec::Segmenter::Load(w->modelPath);
        const std::vector<uint8_t>& mask = segmenter->Run(rgb);
        w->mask.assign(mask.begin(), mask.end());
    } catch (const std::exception& e) {
        w->failed = true;
        w->error = e.what();
    } catch (...) {
        w->failed = true;
        w->error = "segmentation failed";
    }
}

void SegmentFrameComplete(napi_env env, napi_status, void* raw) {
    auto* w = static_cast<SegmentFrameWork*>(raw);
    if (w->failed) {
        RejectAsync(env, w->deferred, w->error);
    } else {
        napi_value buffer = nullptr;
        void* data = nullptr;
        if (api().createBuffer &&
            api().createBuffer(env, w->mask.size(), &data, &buffer) == 0 && buffer) {
            if (data && !w->mask.empty()) memcpy(data, w->mask.data(), w->mask.size());
        }
        api().resolveDeferred(env, w->deferred, buffer);
    }
    api().deleteAsyncWork(env, w->work);
    delete w;
}

napi_value SegmentFrameExport(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    napi_value promise = nullptr;
    napi_deferred deferred = nullptr;
    if (!api().createPromise || api().createPromise(env, &deferred, &promise) != 0) return nullptr;
    auto* work = new SegmentFrameWork();
    work->deferred = deferred;
    if (argc >= 1) work->modelPath = ReadStringArg(env, argv[0]);
    if (argc >= 2 && argv[1] && api().getBufferInfo) {
        void* data = nullptr;
        size_t length = 0;
        if (api().getBufferInfo(env, argv[1], &data, &length) == 0 && data && length > 0) {
            const auto* bytes = static_cast<const uint8_t*>(data);
            work->rgba.assign(bytes, bytes + length);
        }
    }
    napi_value name = nullptr;
    api().createStringUtf8(env, "windowrecSegmentFrame", kNodeApiAutoLength, &name);
    if (!api().createAsyncWork ||
        api().createAsyncWork(env, nullptr, name, SegmentFrameExecute, SegmentFrameComplete, work,
                              &work->work) != 0) {
        RejectAsync(env, deferred, "napi_create_async_work failed");
        delete work;
        return promise;
    }
    api().queueAsyncWork(env, work->work);
    return promise;
}

struct RemuxWork : AsyncOp {
    std::string input;
    std::string output;
    windowrec::RemuxStats stats;
};

void RemuxExecute(napi_env, void* raw) {
    auto* w = static_cast<RemuxWork*>(raw);
    try {
        w->stats = windowrec::RemuxToSeekableMatroska(w->input, w->output);
    } catch (const std::exception& e) {
        w->failed = true;
        w->error = e.what();
    } catch (...) {
        w->failed = true;
        w->error = "remux failed";
    }
}

void RemuxComplete(napi_env env, napi_status, void* raw) {
    auto* w = static_cast<RemuxWork*>(raw);
    if (w->failed) {
        RejectAsync(env, w->deferred, w->error);
    } else {
        napi_value obj = nullptr;
        api().createObject(env, &obj);
        if (obj) {
            napi_value packets = nullptr, streams = nullptr, wall = nullptr;
            api().createDouble(env, static_cast<double>(w->stats.packets), &packets);
            api().createInt32(env, static_cast<int32_t>(w->stats.streams), &streams);
            api().createDouble(env, w->stats.wallSec, &wall);
            if (packets) api().setNamedProperty(env, obj, "packets", packets);
            if (streams) api().setNamedProperty(env, obj, "streams", streams);
            if (wall) api().setNamedProperty(env, obj, "wallS", wall);
        }
        api().resolveDeferred(env, w->deferred, obj);
    }
    api().deleteAsyncWork(env, w->work);
    delete w;
}

napi_value RemuxSeekableExport(napi_env env, napi_callback_info info) {
    napi_value argv[2] = {nullptr, nullptr};
    size_t argc = 2;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    napi_value promise = nullptr;
    napi_deferred deferred = nullptr;
    if (!api().createPromise || api().createPromise(env, &deferred, &promise) != 0) return nullptr;
    auto* work = new RemuxWork();
    work->deferred = deferred;
    if (argc >= 1) work->input = ReadStringArg(env, argv[0]);
    if (argc >= 2) work->output = ReadStringArg(env, argv[1]);
    napi_value name = nullptr;
    api().createStringUtf8(env, "windowrecRemuxSeekable", kNodeApiAutoLength, &name);
    if (!api().createAsyncWork ||
        api().createAsyncWork(env, nullptr, name, RemuxExecute, RemuxComplete, work, &work->work) !=
            0) {
        RejectAsync(env, deferred, "napi_create_async_work failed");
        delete work;
        return promise;
    }
    api().queueAsyncWork(env, work->work);
    return promise;
}

struct PreviewPauseGuard {
    struct Saved {
        windowrec::LiveView* view;
        bool playing;
    };
    std::vector<Saved> saved_;
    PreviewPauseGuard() {
        ViewRegistry& registry = Views();
        std::lock_guard<std::mutex> lock(registry.mutex);
        for (auto& entry : registry.views) {
            windowrec::LiveView* view = entry.second.get();
            if (!view) continue;
            const bool playing = view->State().Playing();
            if (playing) view->State().SetPlaying(false);
            saved_.push_back({view, playing});
        }
    }
    ~PreviewPauseGuard() {
        for (const Saved& s : saved_) {
            if (s.playing) s.view->State().SetPlaying(true);
        }
    }
};

struct ProgressReporter {
    napi_threadsafe_function tsfn = nullptr;
    std::chrono::steady_clock::time_point last{};
    bool any = false;

    static void CallJs(napi_env env, napi_value callback, void*, void* data) {
        if (!env || !callback) return;
        napi_value arg = nullptr;
        napi_value undefined = nullptr;
        napi_value result = nullptr;
        api().createDouble(env, static_cast<double>(reinterpret_cast<uintptr_t>(data)), &arg);
        if (api().getUndefined) api().getUndefined(env, &undefined);
        napi_value argv[1] = {arg};
        if (arg && undefined && api().callFunction) {
            api().callFunction(env, undefined, callback, 1, argv, &result);
        }
    }

    void Setup(napi_env env, napi_value callback) {
        if (!callback || !api().createTsfn || !api().callTsfn) return;
        napi_value name = nullptr;
        api().createStringUtf8(env, "windowrecProgress", kNodeApiAutoLength, &name);
        api().createTsfn(env, callback, nullptr, name, 0, 1, nullptr, nullptr, nullptr, &CallJs,
                         &tsfn);
    }

    void Report(uint64_t frames) {
        if (!tsfn || !api().callTsfn) return;
        const auto now = std::chrono::steady_clock::now();
        if (any && now - last < std::chrono::milliseconds(100)) return;
        any = true;
        last = now;
        api().callTsfn(tsfn, reinterpret_cast<void*>(static_cast<uintptr_t>(frames)), 0);
    }

    void Release() {
        if (tsfn && api().releaseTsfn) api().releaseTsfn(tsfn, 0);
        tsfn = nullptr;
    }
};

struct SpeedSpan {
    double srcStart = 0.0;
    double srcEnd = 0.0;
    double outStart = 0.0;
    double outEnd = 0.0;
    double speed = 1.0;
};

std::vector<SpeedSpan> BuildSpeedSpans(const windowrec::SceneConfig& config, int clipIndex,
                                       double clipStart, double clipEnd) {
    std::vector<double> breaks = {clipStart, clipEnd};
    for (const windowrec::SpeedRegionConfig& r : config.speedRegions) {
        if (r.clipIndex >= 0 && r.clipIndex != clipIndex) continue;
        for (float edge : {r.startSec, r.endSec}) {
            if (edge > clipStart && edge < clipEnd) breaks.push_back(edge);
        }
    }
    std::sort(breaks.begin(), breaks.end());
    breaks.erase(std::unique(breaks.begin(), breaks.end()), breaks.end());
    std::vector<SpeedSpan> spans;
    double outCursor = 0.0;
    for (size_t i = 0; i + 1 < breaks.size(); ++i) {
        const double a = breaks[i];
        const double b = breaks[i + 1];
        if (b - a <= 1e-6) continue;
        const double mid = (a + b) * 0.5;
        double speed = 1.0;
        for (const windowrec::SpeedRegionConfig& r : config.speedRegions) {
            if (r.clipIndex >= 0 && r.clipIndex != clipIndex) continue;
            if (mid >= r.startSec && mid < r.endSec) {
                speed = r.speed > 0.0 ? r.speed : 1.0;
                break;
            }
        }
        const double outLen = (b - a) / speed;
        spans.push_back(SpeedSpan{a, b, outCursor, outCursor + outLen, speed});
        outCursor += outLen;
    }
    return spans;
}

double MapOutputToSource(const std::vector<SpeedSpan>& spans, double outTime) {
    for (const SpeedSpan& s : spans) {
        if (outTime >= s.outStart && outTime < s.outEnd) {
            return s.srcStart + (outTime - s.outStart) * s.speed;
        }
    }
    return spans.empty() ? outTime : spans.back().srcEnd;
}

void ConformClipAudioWithSpeed(const windowrec::AudioWindowResult& decoded,
                               const std::vector<SpeedSpan>& spans, double clipStart,
                               size_t targetSamples,
                               std::array<std::vector<float>, windowrec::kAudioOutputChannels>* out) {
    for (int ch = 0; ch < 2; ++ch) out->at(ch).clear();
    for (const SpeedSpan& span : spans) {
        const size_t srcStart = static_cast<size_t>(
            std::max<int64_t>(0, static_cast<int64_t>(std::llround((span.srcStart - clipStart) * 48000.0))));
        const size_t srcLen = static_cast<size_t>(
            std::max<int64_t>(0, static_cast<int64_t>(std::llround((span.srcEnd - span.srcStart) * 48000.0))));
        const size_t target = static_cast<size_t>(
            std::max<int64_t>(1, static_cast<int64_t>(std::llround((span.outEnd - span.outStart) * 48000.0))));
        std::array<std::vector<float>, 2> piece;
        for (int ch = 0; ch < 2; ++ch) {
            piece[ch].reserve(srcLen);
            for (size_t i = 0; i < srcLen; ++i) {
                const size_t at = srcStart + i;
                piece[ch].push_back(at < decoded.pcm[ch].size() ? decoded.pcm[ch][at] : 0.0f);
            }
        }
        if (std::fabs(span.speed - 1.0) < 1e-4) {
            if (piece[0].size() > target) {
                piece[0].resize(target);
                piece[1].resize(target);
            }
        } else {
            auto stretched = windowrec::StretchPcmWithAtempo(piece, target, span.speed);
            if (stretched) {
                piece = std::move(*stretched);
            } else if (piece[0].size() > 1) {
                for (int ch = 0; ch < 2; ++ch) {
                    std::vector<float> resampled(target, 0.0f);
                    for (size_t i = 0; i < target; ++i) {
                        const double pos = static_cast<double>(i) * piece[ch].size() / target;
                        const size_t i0 = std::min(static_cast<size_t>(pos), piece[ch].size() - 1);
                        const size_t i1 = std::min(i0 + 1, piece[ch].size() - 1);
                        const float frac = static_cast<float>(pos - static_cast<double>(i0));
                        resampled[i] = piece[ch][i0] * (1.0f - frac) + piece[ch][i1] * frac;
                    }
                    piece[ch] = std::move(resampled);
                }
            }
        }
        for (int ch = 0; ch < 2; ++ch) {
            const size_t want = target;
            piece[ch].resize(want, 0.0f);
            out->at(ch).insert(out->at(ch).end(), piece[ch].begin(), piece[ch].end());
        }
    }
    for (int ch = 0; ch < 2; ++ch) {
        out->at(ch).resize(targetSamples, 0.0f);
    }
}

struct CheckShaderWork : AsyncOp {
    std::string code;
    std::string params;
    bool image = false;
    std::string checkError;
    std::string tier;
    double frameReads = 0.0;
    double iterations = 0.0;
};

void CheckShaderExecute(napi_env, void* raw) {
    auto* w = static_cast<CheckShaderWork*>(raw);
    try {
        auto& bridge = goBridge();
        if (!bridge.checkShader) {
            w->failed = true;
            w->error = "Go shader-effect checker unavailable";
            return;
        }
        char* text = bridge.checkShader(w->code.c_str(), w->params.c_str(), w->image ? 1 : 0);
        if (!text) {
            w->failed = true;
            w->error = "shader-effect check returned no result";
            return;
        }
        std::string result(text);
        if (bridge.freeString) bridge.freeString(text);
        size_t start = 0;
        while (start < result.size()) {
            size_t end = result.find('\n', start);
            if (end == std::string::npos) end = result.size();
            const std::string line = result.substr(start, end - start);
            const size_t eq = line.find('=');
            if (eq != std::string::npos) {
                const std::string key = line.substr(0, eq);
                const std::string value = line.substr(eq + 1);
                if (key == "err") w->checkError = value;
                else if (key == "tier") w->tier = value;
                else if (key == "reads") w->frameReads = std::atof(value.c_str());
                else if (key == "iterations") w->iterations = std::atof(value.c_str());
            }
            start = end + 1;
        }
    } catch (const std::exception& e) {
        w->failed = true;
        w->error = e.what();
    } catch (...) {
        w->failed = true;
        w->error = "shader-effect check failed";
    }
}

void CheckShaderComplete(napi_env env, napi_status, void* raw) {
    auto* w = static_cast<CheckShaderWork*>(raw);
    if (w->failed) {
        RejectAsync(env, w->deferred, w->error);
    } else {
        napi_value obj = nullptr;
        api().createObject(env, &obj);
        if (obj) {
            if (!w->checkError.empty()) {
                napi_value error = nullptr;
                api().createStringUtf8(env, w->checkError.c_str(), w->checkError.size(), &error);
                if (error) api().setNamedProperty(env, obj, "error", error);
            } else {
                napi_value tier = nullptr, reads = nullptr, iterations = nullptr;
                api().createStringUtf8(env, w->tier.c_str(), w->tier.size(), &tier);
                api().createDouble(env, w->frameReads, &reads);
                api().createDouble(env, w->iterations, &iterations);
                if (tier) api().setNamedProperty(env, obj, "tier", tier);
                if (reads) api().setNamedProperty(env, obj, "frameReads", reads);
                if (iterations) api().setNamedProperty(env, obj, "iterations", iterations);
            }
        }
        api().resolveDeferred(env, w->deferred, obj);
    }
    api().deleteAsyncWork(env, w->work);
    delete w;
}

napi_value CheckShaderEffectExport(napi_env env, napi_callback_info info) {
    napi_value argv[3] = {nullptr, nullptr, nullptr};
    size_t argc = 3;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    napi_value promise = nullptr;
    napi_deferred deferred = nullptr;
    if (!api().createPromise || api().createPromise(env, &deferred, &promise) != 0) return nullptr;
    auto* work = new CheckShaderWork();
    work->deferred = deferred;
    if (argc >= 1) work->code = ReadStringArg(env, argv[0]);
    if (argc >= 2) work->params = ReadStringArg(env, argv[1]);
    if (argc >= 3) work->image = BoolArg(env, argv[2], false);
    napi_value name = nullptr;
    api().createStringUtf8(env, "windowrecCheckShaderEffect", kNodeApiAutoLength, &name);
    if (!api().createAsyncWork ||
        api().createAsyncWork(env, nullptr, name, CheckShaderExecute, CheckShaderComplete, work,
                              &work->work) != 0) {
        RejectAsync(env, deferred, "napi_create_async_work failed");
        delete work;
        return promise;
    }
    api().queueAsyncWork(env, work->work);
    return promise;
}

struct ExportClipSpec {
    std::string screenPath;
    std::string webcamPath;
    double sourceStartSec = 0.0;
    double sourceEndSec = 0.0;
    double webcamOffsetSec = 0.0;
};

void FillCursorDrawState(const windowrec::SceneConfig& config,
                         const windowrec::PreviewLayout& layout, const std::string& screenPath,
                         double sourceTime, uint32_t outH, windowrec::CursorDrawState* out) {
    if (!config.cursorShow || !out) return;
    float cx = 0.0f, cy = 0.0f, opacity = 1.0f;
    if (!windowrec::SampleCursor(screenPath + ".cursor.json", sourceTime, config.cursorAutoHide,
                                 &cx, &cy, &opacity)) {
        return;
    }
    out->visible = true;
    const float uSpan = std::max(layout.zoomSrc[2] - layout.zoomSrc[0], 1e-5f);
    const float vSpan = std::max(layout.zoomSrc[3] - layout.zoomSrc[1], 1e-5f);
    const float nx = (cx - layout.zoomSrc[0]) / uSpan;
    const float ny = (cy - layout.zoomSrc[1]) / vSpan;
    out->x = layout.screenDst[0] + nx * layout.screenDst[2];
    out->y = layout.screenDst[1] + ny * layout.screenDst[3];
    out->opacity = opacity;
    out->sizePx = (34.0f / 1080.0f) * static_cast<float>(outH) * config.cursorSize;
    for (int i = 0; i < 4; ++i) out->clip[i] = layout.screenDst[i];
}

windowrec::CursorSpriteResource MakeCursorSprite(windowrec::Gpu& gpu,
                                                 Microsoft::WRL::ComPtr<ID3D11ShaderResourceView>* keep) {
    uint32_t width = 0, height = 0;
    float hotspot[2] = {0.12f, 0.10f};
    *keep = windowrec::MakeArrowCursorSpriteSrv(gpu.device.Get(), &width, &height, hotspot);
    windowrec::CursorSpriteResource sprite;
    sprite.srv = keep->Get();
    sprite.width = width;
    sprite.height = height;
    sprite.hotspot[0] = hotspot[0];
    sprite.hotspot[1] = hotspot[1];
    return sprite;
}

struct ExportMultiWork : AsyncOp {
    std::vector<ExportClipSpec> clips;
    std::string outPath;
    windowrec::SceneConfig sceneConfig;
    uint32_t width = 1920;
    uint32_t height = 1080;
    int fps = 30;
    windowrec::ExportCodec codec = windowrec::ExportCodec::H264;
    int64_t bitrate = 8000000;
    ExportControlBox* control = nullptr;
    bool cancelled = false;
    double frames = 0.0;
    double wallS = 0.0;
    double measuredFps = 0.0;
    double videoDurationS = 0.0;
    ProgressReporter progress;
};

void ExportMultiExecute(napi_env, void* raw) {
    auto* w = static_cast<ExportMultiWork*>(raw);
    const auto started = std::chrono::steady_clock::now();
    try {
        PreviewPauseGuard pause;
        windowrec::Gpu gpu = windowrec::Gpu::CreateAuto(false);
        windowrec::CompositorShaders shaders = windowrec::CreatePreviewShadersFromDxbc(gpu.device.Get());
        windowrec::CoreStates states = windowrec::MakeCoreStates(gpu.device.Get());
        windowrec::Nv12SrvCache cache(gpu.device.Get(), gpu.context.Get());
        windowrec::ImageCache imageCache;
        windowrec::WebcamEffectState webcamFx;
        windowrec::TextRasterizer textRasterizer;
        windowrec::TextAnnotationCache textCache;
        Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> cursorKeep;
        const windowrec::CursorSpriteResource cursorSprite = MakeCursorSprite(gpu, &cursorKeep);
        const auto dims = windowrec::NormalizeRenderSize(w->width, w->height);
        const uint32_t outW = dims.first;
        const uint32_t outH = dims.second;
        windowrec::Targets targets = windowrec::MakeTargets(gpu.device.Get(), outW, outH);

        std::remove(w->outPath.c_str());
        windowrec::Mp4ExportSink sink(w->codec, outW, outH, w->fps, w->bitrate, w->outPath, nullptr);
        std::vector<uint8_t> rgba;
        std::array<std::vector<float>, windowrec::kAudioOutputChannels> totalAudio;
        int64_t outIndex = 0;
        auto checkCancel = [&]() {
            if (w->control && w->control->state.load() == ExportControlBox::Cancelled) {
                w->cancelled = true;
                throw std::runtime_error("MP4_EXPORT_CANCELLED");
            }
        };
        auto isCancelled = [&]() {
            return w->control && w->control->state.load() == ExportControlBox::Cancelled;
        };
        for (size_t clipIndex = 0; clipIndex < w->clips.size(); ++clipIndex) {
            const ExportClipSpec& clip = w->clips[clipIndex];
            checkCancel();
            auto screen = windowrec::Decoder::Open(clip.screenPath, gpu);
            std::unique_ptr<windowrec::Decoder> webcam;
            if (!clip.webcamPath.empty() && clip.webcamPath != clip.screenPath) {
                try {
                    webcam = windowrec::Decoder::Open(clip.webcamPath, gpu);
                } catch (...) {
                    webcam.reset();
                }
            }
            cache.Clear();
            int64_t clipFrames = 0;
            const bool bounded = clip.sourceEndSec > clip.sourceStartSec;
            std::vector<SpeedSpan> speedSpans;
            double speedOutEnd = 0.0;
            bool hasSpeedChange = false;
            if (bounded) {
                speedSpans = BuildSpeedSpans(w->sceneConfig, static_cast<int>(clipIndex),
                                             clip.sourceStartSec, clip.sourceEndSec);
                if (!speedSpans.empty()) speedOutEnd = speedSpans.back().outEnd;
                for (const SpeedSpan& s : speedSpans) {
                    if (std::fabs(s.speed - 1.0) > 1e-4) hasSpeedChange = true;
                }
            }
            for (int64_t k = 0;; ++k) {
                checkCancel();
                const double outTime = static_cast<double>(k) / static_cast<double>(w->fps);
                if (bounded && speedOutEnd > 0.0 && outTime >= speedOutEnd - 1e-6) break;
                double sourceTime;
                if (bounded && speedOutEnd > 0.0) {
                    sourceTime = MapOutputToSource(speedSpans, outTime);
                } else {
                    sourceTime = clip.sourceStartSec + outTime;
                    if (bounded && sourceTime >= clip.sourceEndSec - 1e-6) break;
                }
                AVFrame* frame = screen->SeekTo(sourceTime);
                if (!frame) break;
                if (webcam) {
                    webcam->SeekTo(std::max(0.0, sourceTime - clip.webcamOffsetSec));
                }
                const windowrec::PreviewLayout layout = windowrec::ResolvePreviewLayout(
                    w->sceneConfig, outW, outH, static_cast<int>(clipIndex), sourceTime);
                windowrec::CursorDrawState cursorState;
                FillCursorDrawState(w->sceneConfig, layout, clip.screenPath, sourceTime, outH,
                                    &cursorState);
                if (!windowrec::RenderComposedRgba(gpu, shaders, states, *screen, webcam.get(), outW,
                                                   outH, targets, cache, &imageCache, &webcamFx,
                                                   &textRasterizer, &textCache, layout,
                                                   cursorState, cursorSprite, rgba)) {
                    continue;
                }
                sink.SendSoftwareFrame(outIndex, [&](uint8_t* yPlane, int yStride, uint8_t* uvPlane,
                                                     int uvStride) {
                    for (uint32_t y = 0; y < outH; ++y) {
                        for (uint32_t x = 0; x < outW; ++x) {
                            const size_t at = (static_cast<size_t>(y) * outW + x) * 4;
                            const float r = rgba[at] / 255.0f;
                            const float g = rgba[at + 1] / 255.0f;
                            const float b = rgba[at + 2] / 255.0f;
                            const float yv = 0.2126f * r + 0.7152f * g + 0.0722f * b;
                            yPlane[static_cast<size_t>(y) * yStride + x] =
                                static_cast<uint8_t>(std::lround(std::clamp((16.0f + 219.0f * yv) / 255.0f, 0.0f, 1.0f) * 255.0f));
                        }
                    }
                    for (uint32_t y = 0; y < outH; y += 2) {
                        for (uint32_t x = 0; x < outW; x += 2) {
                            float r = 0.0f, g = 0.0f, b = 0.0f;
                            for (uint32_t dy = 0; dy < 2; ++dy) {
                                for (uint32_t dx = 0; dx < 2; ++dx) {
                                    const size_t at = (static_cast<size_t>(y + dy) * outW + (x + dx)) * 4;
                                    r += rgba[at] / 255.0f;
                                    g += rgba[at + 1] / 255.0f;
                                    b += rgba[at + 2] / 255.0f;
                                }
                            }
                            r *= 0.25f; g *= 0.25f; b *= 0.25f;
                            const float yp = 0.2126f * r + 0.7152f * g + 0.0722f * b;
                            const float cb = (b - yp) / 1.8556f;
                            const float cr = (r - yp) / 1.5748f;
                            const size_t uvAt = static_cast<size_t>(y / 2) * uvStride + (x / 2) * 2;
                            uvPlane[uvAt] = static_cast<uint8_t>(std::lround(std::clamp((128.0f + 224.0f * cb) / 255.0f, 0.0f, 1.0f) * 255.0f));
                            uvPlane[uvAt + 1] = static_cast<uint8_t>(std::lround(std::clamp((128.0f + 224.0f * cr) / 255.0f, 0.0f, 1.0f) * 255.0f));
                        }
                    }
                });
                ++outIndex;
                ++clipFrames;
                w->progress.Report(static_cast<uint64_t>(outIndex));
            }
            const size_t clipSamples = static_cast<size_t>(std::max<int64_t>(
                0, static_cast<int64_t>(std::llround(static_cast<double>(clipFrames) * 48000.0 / w->fps))));
            std::vector<float> left(clipSamples, 0.0f), right(clipSamples, 0.0f);
            if (clipSamples > 0) {
                try {
                    const double clipDuration = static_cast<double>(clipFrames) / w->fps;
                    const double sourceEnd = hasSpeedChange && !speedSpans.empty()
                                                 ? speedSpans.back().srcEnd
                                                 : clip.sourceStartSec + clipDuration;
                    auto decoded = windowrec::DecodeClipAudioWindow(
                        clip.screenPath, clip.sourceStartSec, sourceEnd, isCancelled);
                    if (decoded) {
                        std::array<std::vector<float>, 2> conformed;
                        if (hasSpeedChange) {
                            ConformClipAudioWithSpeed(*decoded, speedSpans,
                                                      clip.sourceStartSec, clipSamples,
                                                      &conformed);
                        } else {
                            conformed[0] = decoded->pcm[0];
                            conformed[1] = decoded->pcm[1];
                        }
                        float gainDb = 0.0f;
                        try {
                            gainDb = windowrec::LoudnessGainDbCancellable(clip.screenPath,
                                                                         isCancelled);
                        } catch (const windowrec::ExportCancelled&) {
                            throw;
                        } catch (...) {
                            gainDb = 0.0f;
                        }
                        const float gain = gainDb == 0.0f ? 1.0f : std::pow(10.0f, gainDb / 20.0f);
                        const size_t n = std::min(clipSamples, conformed[0].size());
                        for (size_t i = 0; i < n; ++i) {
                            left[i] = conformed[0][i] * gain;
                            right[i] = conformed[1][i] * gain;
                        }
                    }
                } catch (const windowrec::ExportCancelled&) {
                    w->cancelled = true;
                    throw std::runtime_error("MP4_EXPORT_CANCELLED");
                } catch (const std::exception& e) {
                    fprintf(stderr, "[pipeline] warning: audio decode of %s failed (%s); keeping silence\n",
                            clip.screenPath.c_str(), e.what());
                }
            }
            totalAudio[0].insert(totalAudio[0].end(), left.begin(), left.end());
            totalAudio[1].insert(totalAudio[1].end(), right.begin(), right.end());
        }
        checkCancel();
        sink.FinishVideo();
        if (outIndex > 0) {
            const size_t samples = static_cast<size_t>(std::max<int64_t>(
                1, static_cast<int64_t>(std::llround(static_cast<double>(outIndex) * 48000.0 / w->fps))));
            for (int ch = 0; ch < 2; ++ch) {
                totalAudio[ch].resize(samples, 0.0f);
            }
            for (const windowrec::AudioTrackConfig& track : w->sceneConfig.audioTracks) {
                checkCancel();
                try {
                    auto decoded = windowrec::DecodeClipAudioWindow(
                        track.path, track.trimStartSec, track.trimEndSec, isCancelled);
                    if (!decoded) continue;
                    float gainDb = track.gainDb;
                    if (track.kind == "voiceover") {
                        try {
                            gainDb += windowrec::LoudnessGainDbCancellable(track.path,
                                                                         isCancelled);
                        } catch (const windowrec::ExportCancelled&) {
                            throw;
                        } catch (...) {
                        }
                    }
                    const float gain = std::pow(10.0f, gainDb / 20.0f);
                    const size_t startSample = static_cast<size_t>(
                        std::max<int64_t>(0, static_cast<int64_t>(
                                                 std::llround(track.startSec * 48000.0))));
                    const size_t n = decoded->pcm[0].size();
                    const size_t fadeIn = std::min<size_t>(
                        n, static_cast<size_t>(std::max(0.0f, track.fadeInSec) * 48000.0f));
                    const size_t fadeOut = std::min<size_t>(
                        n, static_cast<size_t>(std::max(0.0f, track.fadeOutSec) * 48000.0f));
                    for (size_t i = 0; i < n; ++i) {
                        const size_t pos = startSample + i;
                        if (pos >= samples) break;
                        float env = 1.0f;
                        if (fadeIn > 0 && i < fadeIn) {
                            env *= static_cast<float>(i) / static_cast<float>(fadeIn);
                        }
                        if (fadeOut > 0 && i + fadeOut > n) {
                            env *= static_cast<float>(n - i) / static_cast<float>(fadeOut);
                        }
                        const float scale = gain * env;
                        totalAudio[0][pos] += decoded->pcm[0][i] * scale;
                        totalAudio[1][pos] += decoded->pcm[1][i] * scale;
                    }
                } catch (const windowrec::ExportCancelled&) {
                    w->cancelled = true;
                    throw std::runtime_error("MP4_EXPORT_CANCELLED");
                } catch (const std::exception& e) {
                    fprintf(stderr, "[pipeline] warning: audio track %s failed (%s); skipped\n",
                            track.path.c_str(), e.what());
                }
            }
            if (w->sceneConfig.clickSound.present && w->sceneConfig.clickSound.hits.size() > 0) {
                std::optional<windowrec::AudioWindowResult> downPcm;
                std::optional<windowrec::AudioWindowResult> upPcm;
                auto loadClick = [&](const std::string& path) {
                    auto decoded = windowrec::DecodeClipAudioWindow(path, 0.0, 0.5, isCancelled);
                    return decoded;
                };
                for (const windowrec::ClickSoundHit& hit : w->sceneConfig.clickSound.hits) {
                    checkCancel();
                    const std::string& path = hit.release ? w->sceneConfig.clickSound.upPath
                                                          : w->sceneConfig.clickSound.downPath;
                    if (path.empty()) continue;
                    std::optional<windowrec::AudioWindowResult>* slot =
                        hit.release ? &upPcm : &downPcm;
                    if (!slot->has_value()) {
                        try {
                            *slot = loadClick(path);
                        } catch (const windowrec::ExportCancelled&) {
                            w->cancelled = true;
                            throw std::runtime_error("MP4_EXPORT_CANCELLED");
                        } catch (const std::exception& e) {
                            fprintf(stderr, "[pipeline] warning: click sound %s failed (%s)\n",
                                    path.c_str(), e.what());
                            slot->reset();
                            continue;
                        }
                    }
                    if (!slot->has_value() || !*slot) continue;
                    const auto& pcm = (*slot)->pcm;
                    const size_t startSample = static_cast<size_t>(
                        std::max<int64_t>(0, static_cast<int64_t>(
                                                 std::llround(hit.timeSec * 48000.0))));
                    const float gain = hit.gain;
                    const size_t n = pcm[0].size();
                    for (size_t i = 0; i < n; ++i) {
                        const size_t pos = startSample + i;
                        if (pos >= samples) break;
                        totalAudio[0][pos] += pcm[0][i] * gain;
                        totalAudio[1][pos] += pcm[1][i] * gain;
                    }
                }
            }
            for (int ch = 0; ch < 2; ++ch) {
                for (float& sample : totalAudio[ch]) sample = std::clamp(sample, -1.0f, 1.0f);
            }
            sink.EncodeAudio(totalAudio);
        }
        sink.WriteTrailer();
        const auto elapsed = std::chrono::duration<double>(std::chrono::steady_clock::now() - started).count();
        w->frames = static_cast<double>(outIndex);
        w->wallS = elapsed;
        w->measuredFps = elapsed > 0.0 ? static_cast<double>(outIndex) / elapsed : 0.0;
        w->videoDurationS = static_cast<double>(outIndex) / w->fps;
    } catch (const std::exception& e) {
        if (w->cancelled) std::remove(w->outPath.c_str());
        w->failed = true;
        w->error = e.what();
    } catch (...) {
        if (w->cancelled) std::remove(w->outPath.c_str());
        w->failed = true;
        w->error = "MP4 export failed";
    }
}

void ExportMultiComplete(napi_env env, napi_status, void* raw) {
    auto* w = static_cast<ExportMultiWork*>(raw);
    if (w->failed) {
        RejectAsync(env, w->deferred, w->error);
    } else {
        napi_value obj = nullptr;
        api().createObject(env, &obj);
        if (obj) {
            napi_value frames = nullptr, wall = nullptr, fps = nullptr, duration = nullptr;
            api().createDouble(env, w->frames, &frames);
            api().createDouble(env, w->wallS, &wall);
            api().createDouble(env, w->measuredFps, &fps);
            api().createDouble(env, w->videoDurationS, &duration);
            if (frames) api().setNamedProperty(env, obj, "frames", frames);
            if (wall) api().setNamedProperty(env, obj, "wallS", wall);
            if (fps) api().setNamedProperty(env, obj, "fps", fps);
            if (duration) api().setNamedProperty(env, obj, "videoDurationS", duration);
        }
        api().resolveDeferred(env, w->deferred, obj);
    }
    api().deleteAsyncWork(env, w->work);
    w->progress.Release();
    delete w;
}

napi_value ExportMultiExport(napi_env env, napi_callback_info info) {
    napi_value argv[6] = {nullptr, nullptr, nullptr, nullptr, nullptr, nullptr};
    size_t argc = 6;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    napi_value promise = nullptr;
    napi_deferred deferred = nullptr;
    if (!api().createPromise || api().createPromise(env, &deferred, &promise) != 0) return nullptr;
    auto* work = new ExportMultiWork();
    work->deferred = deferred;
    if (argc >= 2) work->outPath = ReadStringArg(env, argv[1]);
    if (argc >= 3 && argv[2]) {
        work->sceneConfig = windowrec::ParseSceneConfig(ReadStringArg(env, argv[2]));
    }
    if (argc >= 4 && argv[3]) {
        napi_value params = argv[3];
        const int64_t width = IntArg(env, NamedProp(env, params, "width"), work->width);
        const int64_t height = IntArg(env, NamedProp(env, params, "height"), work->height);
        const int64_t fps = IntArg(env, NamedProp(env, params, "fps"), work->fps);
        const int64_t bitrate = IntArg(env, NamedProp(env, params, "bitrate"), work->bitrate);
        work->width = static_cast<uint32_t>(std::max<int64_t>(2, width));
        work->height = static_cast<uint32_t>(std::max<int64_t>(2, height));
        work->fps = static_cast<int>(std::max<int64_t>(1, fps));
        work->bitrate = bitrate > 0 ? bitrate : work->bitrate;
        const std::string codec = ReadStringArg(env, NamedProp(env, params, "codec"));
        if (codec == "h265") work->codec = windowrec::ExportCodec::H265;
    }
    if (argc >= 6 && argv[5]) {
        void* ptr = nullptr;
        if (api().getValueExternal && api().getValueExternal(env, argv[5], &ptr) == 0) {
            work->control = static_cast<ExportControlBox*>(ptr);
        }
    }
    if (argc >= 1 && argv[0] && api().getArrayLength && api().getElement) {
        uint32_t count = 0;
        if (api().getArrayLength(env, argv[0], &count) == 0) {
            for (uint32_t i = 0; i < count; ++i) {
                napi_value item = nullptr;
                if (api().getElement(env, argv[0], i, &item) != 0 || !item) continue;
                ExportClipSpec clip;
                clip.screenPath = ReadStringArg(env, NamedProp(env, item, "screenPath"));
                clip.webcamPath = ReadStringArg(env, NamedProp(env, item, "webcamPath"));
                clip.sourceStartSec = DoubleArg(env, NamedProp(env, item, "sourceStartSec"), 0.0);
                clip.sourceEndSec = DoubleArg(env, NamedProp(env, item, "sourceEndSec"), 0.0);
                clip.webcamOffsetSec = DoubleArg(env, NamedProp(env, item, "webcamOffsetSec"), 0.0);
                work->clips.push_back(std::move(clip));
            }
        }
    }
    work->progress.Setup(env, argc >= 5 ? argv[4] : nullptr);
    napi_value name = nullptr;
    api().createStringUtf8(env, "windowrecExportMulti", kNodeApiAutoLength, &name);
    if (!api().createAsyncWork ||
        api().createAsyncWork(env, nullptr, name, ExportMultiExecute, ExportMultiComplete, work,
                              &work->work) != 0) {
        RejectAsync(env, deferred, "napi_create_async_work failed");
        delete work;
        return promise;
    }
    api().queueAsyncWork(env, work->work);
    return promise;
}

std::string GoGifErrorText() {
    auto& bridge = goBridge();
    if (bridge.gifLastError) {
        const char* message = bridge.gifLastError();
        if (message && *message) return message;
    }
    return "GIF export failed";
}

struct ExportGifWork : AsyncOp {
    std::vector<ExportClipSpec> clips;
    std::string outPath;
    windowrec::SceneConfig sceneConfig;
    uint32_t width = 854;
    uint32_t height = 480;
    int fps = 12;
    int loopCount = 0;
    bool dither = true;
    ExportControlBox* control = nullptr;
    bool cancelled = false;
    int gifId = 0;
    uint64_t frames = 0;
    uint64_t fileBytes = 0;
    double wallS = 0.0;
    double measuredFps = 0.0;
    double videoDurationS = 0.0;
    ProgressReporter progress;
};

void ExportGifExecute(napi_env, void* raw) {
    auto* w = static_cast<ExportGifWork*>(raw);
    const auto started = std::chrono::steady_clock::now();
    auto& bridge = goBridge();
    try {
        PreviewPauseGuard pause;
        if (!bridge.gifStart || !bridge.gifAddFrame || !bridge.gifFinish || !bridge.gifAbort) {
            throw std::runtime_error("Go GIF bridge is unavailable");
        }
        windowrec::Gpu gpu = windowrec::Gpu::CreateAuto(false);
        windowrec::CompositorShaders shaders = windowrec::CreatePreviewShadersFromDxbc(gpu.device.Get());
        windowrec::CoreStates states = windowrec::MakeCoreStates(gpu.device.Get());
        windowrec::Nv12SrvCache cache(gpu.device.Get(), gpu.context.Get());
        windowrec::ImageCache imageCache;
        windowrec::WebcamEffectState webcamFx;
        windowrec::TextRasterizer textRasterizer;
        windowrec::TextAnnotationCache textCache;
        Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> cursorKeep;
        const windowrec::CursorSpriteResource cursorSprite = MakeCursorSprite(gpu, &cursorKeep);
        const uint32_t outW = w->width;
        const uint32_t outH = w->height;
        windowrec::Targets targets = windowrec::MakeTargets(gpu.device.Get(), outW, outH);

        const int gifId = bridge.gifStart(w->outPath.c_str(), static_cast<int>(outW),
                                          static_cast<int>(outH), w->fps, w->loopCount,
                                          w->dither ? 1 : 0);
        if (gifId <= 0) throw std::runtime_error(GoGifErrorText());
        w->gifId = gifId;

        std::vector<uint8_t> rgba;
        auto checkCancel = [&]() {
            if (w->control && w->control->state.load() == ExportControlBox::Cancelled) {
                w->cancelled = true;
                throw std::runtime_error("GIF_EXPORT_CANCELLED");
            }
        };
        for (size_t clipIndex = 0; clipIndex < w->clips.size(); ++clipIndex) {
            const ExportClipSpec& clip = w->clips[clipIndex];
            checkCancel();
            auto screen = windowrec::Decoder::Open(clip.screenPath, gpu);
            std::unique_ptr<windowrec::Decoder> webcam;
            if (!clip.webcamPath.empty() && clip.webcamPath != clip.screenPath) {
                try {
                    webcam = windowrec::Decoder::Open(clip.webcamPath, gpu);
                } catch (...) {
                    webcam.reset();
                }
            }
            cache.Clear();
            const bool bounded = clip.sourceEndSec > clip.sourceStartSec;
            std::vector<SpeedSpan> gifSpans;
            double gifOutEnd = 0.0;
            if (bounded) {
                gifSpans = BuildSpeedSpans(w->sceneConfig, static_cast<int>(clipIndex),
                                           clip.sourceStartSec, clip.sourceEndSec);
                if (!gifSpans.empty()) gifOutEnd = gifSpans.back().outEnd;
            }
            for (int64_t k = 0;; ++k) {
                checkCancel();
                const double outTime = static_cast<double>(k) / static_cast<double>(w->fps);
                if (bounded && gifOutEnd > 0.0 && outTime >= gifOutEnd - 1e-6) break;
                double sourceTime;
                if (bounded && gifOutEnd > 0.0) {
                    sourceTime = MapOutputToSource(gifSpans, outTime);
                } else {
                    sourceTime = clip.sourceStartSec + outTime;
                    if (bounded && sourceTime >= clip.sourceEndSec - 1e-6) break;
                }
                AVFrame* frame = screen->SeekTo(sourceTime);
                if (!frame) break;
                if (webcam) webcam->SeekTo(std::max(0.0, sourceTime - clip.webcamOffsetSec));
                const windowrec::PreviewLayout layout = windowrec::ResolvePreviewLayout(
                    w->sceneConfig, outW, outH, static_cast<int>(clipIndex), sourceTime);
                windowrec::CursorDrawState cursorState;
                FillCursorDrawState(w->sceneConfig, layout, clip.screenPath, sourceTime, outH,
                                    &cursorState);
                if (!windowrec::RenderComposedRgba(gpu, shaders, states, *screen, webcam.get(), outW,
                                                   outH, targets, cache, &imageCache, &webcamFx,
                                                   &textRasterizer, &textCache, layout,
                                                   cursorState, cursorSprite, rgba)) {
                    continue;
                }
                if (bridge.gifAddFrame(gifId, rgba.data(), static_cast<int>(rgba.size())) != 0) {
                    throw std::runtime_error(GoGifErrorText());
                }
                ++w->frames;
                w->progress.Report(w->frames);
            }
        }
        checkCancel();
        uint64_t frames = 0;
        uint64_t bytes = 0;
        if (bridge.gifFinish(gifId, &frames, &bytes) != 0) {
            w->gifId = 0;
            throw std::runtime_error(GoGifErrorText());
        }
        w->gifId = 0;
        w->frames = frames;
        w->fileBytes = bytes;
        w->wallS = std::chrono::duration<double>(std::chrono::steady_clock::now() - started).count();
        w->measuredFps = w->wallS > 0.0 ? static_cast<double>(frames) / w->wallS : 0.0;
        w->videoDurationS = static_cast<double>(frames) / static_cast<double>(std::max(1, w->fps));
    } catch (const std::exception& e) {
        if (w->gifId > 0 && bridge.gifAbort) bridge.gifAbort(w->gifId);
        w->gifId = 0;
        if (w->cancelled) {
            std::remove(w->outPath.c_str());
            w->error = "GIF_EXPORT_CANCELLED";
        } else {
            w->error = e.what();
        }
        w->failed = true;
    } catch (...) {
        if (w->gifId > 0 && bridge.gifAbort) bridge.gifAbort(w->gifId);
        w->gifId = 0;
        if (w->cancelled) std::remove(w->outPath.c_str());
        w->failed = true;
        w->error = w->cancelled ? "GIF_EXPORT_CANCELLED" : "GIF export failed";
    }
}

void ExportGifComplete(napi_env env, napi_status, void* raw) {
    auto* w = static_cast<ExportGifWork*>(raw);
    if (w->failed) {
        RejectAsync(env, w->deferred, w->error);
    } else {
        napi_value obj = nullptr;
        api().createObject(env, &obj);
        if (obj) {
            napi_value frames = nullptr, wall = nullptr, fps = nullptr, duration = nullptr,
                       bytes = nullptr;
            api().createDouble(env, static_cast<double>(w->frames), &frames);
            api().createDouble(env, w->wallS, &wall);
            api().createDouble(env, w->measuredFps, &fps);
            api().createDouble(env, w->videoDurationS, &duration);
            api().createDouble(env, static_cast<double>(w->fileBytes), &bytes);
            if (frames) api().setNamedProperty(env, obj, "frames", frames);
            if (wall) api().setNamedProperty(env, obj, "wallS", wall);
            if (fps) api().setNamedProperty(env, obj, "fps", fps);
            if (duration) api().setNamedProperty(env, obj, "videoDurationS", duration);
            if (bytes) api().setNamedProperty(env, obj, "fileBytes", bytes);
        }
        api().resolveDeferred(env, w->deferred, obj);
    }
    api().deleteAsyncWork(env, w->work);
    w->progress.Release();
    delete w;
}

napi_value ExportGifExport(napi_env env, napi_callback_info info) {
    napi_value argv[6] = {nullptr, nullptr, nullptr, nullptr, nullptr, nullptr};
    size_t argc = 6;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    napi_value promise = nullptr;
    napi_deferred deferred = nullptr;
    if (!api().createPromise || api().createPromise(env, &deferred, &promise) != 0) return nullptr;
    auto* work = new ExportGifWork();
    work->deferred = deferred;
    if (argc >= 2) work->outPath = ReadStringArg(env, argv[1]);
    if (argc >= 3 && argv[2]) {
        work->sceneConfig = windowrec::ParseSceneConfig(ReadStringArg(env, argv[2]));
    }
    if (argc >= 4 && argv[3]) {
        napi_value params = argv[3];
        const int64_t width = IntArg(env, NamedProp(env, params, "width"), work->width);
        const int64_t height = IntArg(env, NamedProp(env, params, "height"), work->height);
        const int64_t fps = IntArg(env, NamedProp(env, params, "fps"), work->fps);
        const int64_t loopCount = IntArg(env, NamedProp(env, params, "loopCount"), work->loopCount);
        work->width = static_cast<uint32_t>(std::max<int64_t>(1, width));
        work->height = static_cast<uint32_t>(std::max<int64_t>(1, height));
        work->fps = static_cast<int>(std::max<int64_t>(1, fps));
        work->loopCount = static_cast<int>(std::max<int64_t>(0, loopCount));
        work->dither = BoolArg(env, NamedProp(env, params, "dither"), true);
    }
    if (argc >= 6 && argv[5]) {
        void* ptr = nullptr;
        if (api().getValueExternal && api().getValueExternal(env, argv[5], &ptr) == 0) {
            work->control = static_cast<ExportControlBox*>(ptr);
        }
    }
    if (argc >= 1 && argv[0] && api().getArrayLength && api().getElement) {
        uint32_t count = 0;
        if (api().getArrayLength(env, argv[0], &count) == 0) {
            for (uint32_t i = 0; i < count; ++i) {
                napi_value item = nullptr;
                if (api().getElement(env, argv[0], i, &item) != 0 || !item) continue;
                ExportClipSpec clip;
                clip.screenPath = ReadStringArg(env, NamedProp(env, item, "screenPath"));
                clip.webcamPath = ReadStringArg(env, NamedProp(env, item, "webcamPath"));
                clip.sourceStartSec = DoubleArg(env, NamedProp(env, item, "sourceStartSec"), 0.0);
                clip.sourceEndSec = DoubleArg(env, NamedProp(env, item, "sourceEndSec"), 0.0);
                clip.webcamOffsetSec = DoubleArg(env, NamedProp(env, item, "webcamOffsetSec"), 0.0);
                work->clips.push_back(std::move(clip));
            }
        }
    }
    work->progress.Setup(env, argc >= 5 ? argv[4] : nullptr);
    napi_value name = nullptr;
    api().createStringUtf8(env, "windowrecExportGif", kNodeApiAutoLength, &name);
    if (!api().createAsyncWork ||
        api().createAsyncWork(env, nullptr, name, ExportGifExecute, ExportGifComplete, work,
                              &work->work) != 0) {
        RejectAsync(env, deferred, "napi_create_async_work failed");
        delete work;
        return promise;
    }
    api().queueAsyncWork(env, work->work);
    return promise;
}

struct RenderFrameItem {
    int64_t index = 0;
    uint32_t width = 0;
    uint32_t height = 0;
    std::vector<uint8_t> jpeg;
};

struct RenderFramesWork : AsyncOp {
    std::vector<ExportClipSpec> clips;
    windowrec::SceneConfig sceneConfig;
    int fps = 30;
    std::vector<int64_t> frameIndices;
    uint32_t maxWidth = 1920;
    std::vector<RenderFrameItem> results;
};

void RenderFramesExecute(napi_env, void* raw) {
    auto* w = static_cast<RenderFramesWork*>(raw);
    try {
        windowrec::Gpu gpu = windowrec::Gpu::CreateAuto(false);
        windowrec::CompositorShaders shaders = windowrec::CreatePreviewShadersFromDxbc(gpu.device.Get());
        windowrec::CoreStates states = windowrec::MakeCoreStates(gpu.device.Get());
        windowrec::Nv12SrvCache cache(gpu.device.Get(), gpu.context.Get());
        windowrec::ImageCache imageCache;
        windowrec::WebcamEffectState webcamFx;
        windowrec::TextRasterizer textRasterizer;
        windowrec::TextAnnotationCache textCache;
        Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> cursorKeep;
        const windowrec::CursorSpriteResource cursorSprite = MakeCursorSprite(gpu, &cursorKeep);

        uint32_t outW = w->sceneConfig.outputWidth;
        uint32_t outH = w->sceneConfig.outputHeight;
        if (w->maxWidth > 0 && outW > w->maxWidth) {
            const double scale = static_cast<double>(w->maxWidth) / static_cast<double>(outW);
            outW = w->maxWidth;
            outH = static_cast<uint32_t>(std::max(2.0, std::round(outH * scale)));
        }
        outW = std::max(2u, outW & ~1u);
        outH = std::max(2u, outH & ~1u);
        windowrec::Targets targets = windowrec::MakeTargets(gpu.device.Get(), outW, outH);

        struct ClipRange {
            const ExportClipSpec* clip;
            int64_t startFrame;
            int64_t count;
            int clipIndex;
            std::vector<SpeedSpan> spans;
        };
        std::vector<ClipRange> ranges;
        int64_t cursorFrame = 0;
        for (size_t clipIndex = 0; clipIndex < w->clips.size(); ++clipIndex) {
            const ExportClipSpec& clip = w->clips[clipIndex];
            const double span = clip.sourceEndSec - clip.sourceStartSec;
            std::vector<SpeedSpan> spans;
            if (span > 0.0) {
                spans = BuildSpeedSpans(w->sceneConfig, static_cast<int>(clipIndex),
                                        clip.sourceStartSec, clip.sourceEndSec);
            }
            const int64_t count =
                span > 0.0 && !spans.empty()
                    ? std::max<int64_t>(
                          0, static_cast<int64_t>(
                                 std::ceil(spans.back().outEnd * w->fps - 1e-6)))
                    : 0;
            ranges.push_back(ClipRange{&clip, cursorFrame, count, static_cast<int>(clipIndex),
                                       std::move(spans)});
            cursorFrame += count;
        }

        std::vector<uint8_t> rgba;
        for (const int64_t requested : w->frameIndices) {
            const ClipRange* range = nullptr;
            for (const ClipRange& candidate : ranges) {
                if (requested >= candidate.startFrame &&
                    requested < candidate.startFrame + candidate.count) {
                    range = &candidate;
                    break;
                }
            }
            if (!range) continue;
            const ExportClipSpec& clip = *range->clip;
            const double localOutTime =
                static_cast<double>(requested - range->startFrame) / static_cast<double>(w->fps);
            const double sourceTime =
                range->spans.empty()
                    ? clip.sourceStartSec + localOutTime
                    : MapOutputToSource(range->spans, localOutTime);
            const windowrec::PreviewLayout layout = windowrec::ResolvePreviewLayout(
                w->sceneConfig, outW, outH, range->clipIndex, sourceTime);
            auto screen = windowrec::Decoder::Open(clip.screenPath, gpu);
            if (!screen->SeekTo(sourceTime)) continue;
            std::unique_ptr<windowrec::Decoder> webcam;
            if (!clip.webcamPath.empty() && clip.webcamPath != clip.screenPath) {
                try {
                    webcam = windowrec::Decoder::Open(clip.webcamPath, gpu);
                    webcam->SeekTo(std::max(0.0, sourceTime - clip.webcamOffsetSec));
                } catch (...) {
                    webcam.reset();
                }
            }
            cache.Clear();
            windowrec::CursorDrawState cursorState;
            FillCursorDrawState(w->sceneConfig, layout, clip.screenPath, sourceTime, outH,
                                &cursorState);
            if (!windowrec::RenderComposedRgba(gpu, shaders, states, *screen, webcam.get(), outW,
                                               outH, targets, cache, &imageCache, &webcamFx,
                                               &textRasterizer, &textCache, layout, cursorState,
                                               cursorSprite, rgba)) {
                continue;
            }
            RenderFrameItem item;
            item.index = requested;
            item.width = outW;
            item.height = outH;
            item.jpeg = windowrec::EncodeJpegRgba(rgba.data(), outW, outH);
            w->results.push_back(std::move(item));
        }
    } catch (const std::exception& e) {
        w->failed = true;
        w->error = e.what();
    } catch (...) {
        w->failed = true;
        w->error = "renderFrames failed";
    }
}

void RenderFramesComplete(napi_env env, napi_status, void* raw) {
    auto* w = static_cast<RenderFramesWork*>(raw);
    if (w->failed) {
        RejectAsync(env, w->deferred, w->error);
    } else {
        napi_value array = nullptr;
        if (api().createArray) api().createArray(env, &array);
        if (!array) array = NullValue(env);
        for (uint32_t i = 0; array && api().setElement && i < w->results.size(); ++i) {
            const RenderFrameItem& item = w->results[i];
            napi_value obj = nullptr;
            api().createObject(env, &obj);
            if (!obj) continue;
            napi_value index = nullptr, width = nullptr, height = nullptr, jpeg = nullptr;
            api().createDouble(env, static_cast<double>(item.index), &index);
            api().createInt32(env, static_cast<int32_t>(item.width), &width);
            api().createInt32(env, static_cast<int32_t>(item.height), &height);
            void* data = nullptr;
            if (api().createBuffer &&
                api().createBuffer(env, item.jpeg.size(), &data, &jpeg) == 0 && jpeg) {
                if (data && !item.jpeg.empty()) {
                    memcpy(data, item.jpeg.data(), item.jpeg.size());
                }
            } else {
                jpeg = nullptr;
            }
            if (index) api().setNamedProperty(env, obj, "index", index);
            if (width) api().setNamedProperty(env, obj, "width", width);
            if (height) api().setNamedProperty(env, obj, "height", height);
            if (jpeg) api().setNamedProperty(env, obj, "jpeg", jpeg);
            api().setElement(env, array, i, obj);
        }
        api().resolveDeferred(env, w->deferred, array);
    }
    api().deleteAsyncWork(env, w->work);
    delete w;
}

napi_value RenderFramesExport(napi_env env, napi_callback_info info) {
    napi_value argv[5] = {nullptr, nullptr, nullptr, nullptr, nullptr};
    size_t argc = 5;
    api().getCbInfo(env, info, &argc, argv, nullptr, nullptr);
    napi_value promise = nullptr;
    napi_deferred deferred = nullptr;
    if (!api().createPromise || api().createPromise(env, &deferred, &promise) != 0) return nullptr;
    auto* work = new RenderFramesWork();
    work->deferred = deferred;
    if (argc >= 2 && argv[1]) {
        work->sceneConfig = windowrec::ParseSceneConfig(ReadStringArg(env, argv[1]));
    }
    if (argc >= 3) work->fps = static_cast<int>(std::max<int64_t>(1, IntArg(env, argv[2], 30)));
    if (argc >= 5) {
        work->maxWidth = static_cast<uint32_t>(std::max<int64_t>(2, IntArg(env, argv[4], 1920)));
    }
    if (argc >= 4 && argv[3] && api().getArrayLength && api().getElement) {
        uint32_t count = 0;
        if (api().getArrayLength(env, argv[3], &count) == 0) {
            for (uint32_t i = 0; i < count; ++i) {
                napi_value value = nullptr;
                if (api().getElement(env, argv[3], i, &value) != 0 || !value) continue;
                work->frameIndices.push_back(
                    static_cast<int64_t>(std::llround(DoubleArg(env, value, 0.0))));
            }
        }
    }
    if (argc >= 1 && argv[0] && api().getArrayLength && api().getElement) {
        uint32_t count = 0;
        if (api().getArrayLength(env, argv[0], &count) == 0) {
            for (uint32_t i = 0; i < count; ++i) {
                napi_value item = nullptr;
                if (api().getElement(env, argv[0], i, &item) != 0 || !item) continue;
                ExportClipSpec clip;
                clip.screenPath = ReadStringArg(env, NamedProp(env, item, "screenPath"));
                clip.webcamPath = ReadStringArg(env, NamedProp(env, item, "webcamPath"));
                clip.sourceStartSec = DoubleArg(env, NamedProp(env, item, "sourceStartSec"), 0.0);
                clip.sourceEndSec = DoubleArg(env, NamedProp(env, item, "sourceEndSec"), 0.0);
                clip.webcamOffsetSec = DoubleArg(env, NamedProp(env, item, "webcamOffsetSec"), 0.0);
                work->clips.push_back(std::move(clip));
            }
        }
    }
    napi_value name = nullptr;
    api().createStringUtf8(env, "windowrecRenderFrames", kNodeApiAutoLength, &name);
    if (!api().createAsyncWork ||
        api().createAsyncWork(env, nullptr, name, RenderFramesExecute, RenderFramesComplete, work,
                              &work->work) != 0) {
        RejectAsync(env, deferred, "napi_create_async_work failed");
        delete work;
        return promise;
    }
    api().queueAsyncWork(env, work->work);
    return promise;
}
#endif

void Define(napi_env env, napi_value exports, const char* name, napi_callback cb) {
    napi_value fn = nullptr;
    if (api().createFunction(env, name, kNodeApiAutoLength, cb, nullptr, &fn) == 0 && fn) {
        api().setNamedProperty(env, exports, name, fn);
    }
}

} // namespace

extern "C" __declspec(dllexport) napi_value napi_register_module_v1(napi_env env,
                                                                    napi_value exports) {
    if (!env || !exports) return exports;
    if (!EnsureNapi()) return exports;
    Define(env, exports, "goBridgeVersion", GoBridgeVersion);
    Define(env, exports, "goBridgeLoaded", GoBridgeLoaded);
    Define(env, exports, "probeBackend", ProbeBackend);
    Define(env, exports, "segmentationRuntimeAvailable", SegmentationRuntimeAvailable);
    Define(env, exports, "createMp4ExportControl", CreateExportControl);
    Define(env, exports, "cancelMp4Export", CancelExportControl);
    Define(env, exports, "createGifExportControl", CreateExportControl);
    Define(env, exports, "cancelGifExport", CancelExportControl);
    Define(env, exports, "createView", CreateView);
    Define(env, exports, "destroyView", DestroyView);
    Define(env, exports, "setRect", SetRect);
    Define(env, exports, "setPlaying", SetPlaying);
    Define(env, exports, "presentTime", PresentTime);
    Define(env, exports, "setScene", SetScene);
    Define(env, exports, "setActiveClip", SetActiveClip);
    Define(env, exports, "setParam", SetParam);
    Define(env, exports, "readFrame", ReadFrame);
    Define(env, exports, "setSharedFrames", SetSharedFrames);
    Define(env, exports, "readSharedFrame", ReadSharedFrame);
    Define(env, exports, "releaseSharedFrame", ReleaseSharedFrame);
    Define(env, exports, "fatalError", FatalError);
#ifdef WINDOWREC_BRIDGE_FFMPEG
    Define(env, exports, "loudnessGainDb", LoudnessGainDbExport);
    Define(env, exports, "remuxSeekable", RemuxSeekableExport);
    Define(env, exports, "exportMulti", ExportMultiExport);
    Define(env, exports, "exportGif", ExportGifExport);
    Define(env, exports, "renderFrames", RenderFramesExport);
    Define(env, exports, "segmentFrame", SegmentFrameExport);
    Define(env, exports, "checkShaderEffect", CheckShaderEffectExport);
#endif
    return exports;
}
