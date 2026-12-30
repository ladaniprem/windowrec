#pragma once

#include <cstddef>
#include <cstdint>

// Minimal Node-API ABI surface used by the in-repo addon. The host exports the
// symbols (node.exe / electron.exe); this addon resolves them dynamically so it
// needs no node.lib import library.
typedef struct napi_env__* napi_env;
typedef struct napi_value__* napi_value;
typedef struct napi_callback_info__* napi_callback_info;

typedef int napi_status;
typedef napi_value (*napi_callback)(napi_env env, napi_callback_info info);

constexpr size_t kNodeApiAutoLength = static_cast<size_t>(-1);

typedef napi_status (*napi_create_function_fn)(napi_env env, const char* utf8name,
                                               size_t length, napi_callback cb, void* data,
                                               napi_value* result);
typedef napi_status (*napi_set_named_property_fn)(napi_env env, napi_value object,
                                                  const char* utf8name, napi_value value);
typedef napi_status (*napi_create_string_utf8_fn)(napi_env env, const char* str, size_t length,
                                                  napi_value* result);
typedef napi_status (*napi_create_int32_fn)(napi_env env, int32_t value, napi_value* result);
typedef napi_status (*napi_get_boolean_fn)(napi_env env, bool value, napi_value* result);
typedef napi_status (*napi_throw_error_fn)(napi_env env, const char* code, const char* msg);
typedef void (*napi_finalize)(napi_env env, void* finalize_data, void* finalize_hint);
typedef napi_status (*napi_create_external_fn)(napi_env env, void* data, napi_finalize finalize_cb,
                                               void* finalize_hint, napi_value* result);
typedef napi_status (*napi_get_value_external_fn)(napi_env env, napi_value value, void** data);
typedef napi_status (*napi_get_cb_info_fn)(napi_env env, napi_callback_info cbinfo, size_t* argc,
                                           napi_value* argv, napi_value* this_arg, void** data);

typedef struct napi_async_work__* napi_async_work;
typedef struct napi_deferred__* napi_deferred;
typedef void (*napi_async_execute_callback)(napi_env env, void* data);
typedef void (*napi_async_complete_callback)(napi_env env, napi_status status, void* data);

typedef napi_status (*napi_create_promise_fn)(napi_env env, napi_deferred* deferred,
                                              napi_value* promise);
typedef napi_status (*napi_resolve_deferred_fn)(napi_env env, napi_deferred deferred,
                                                napi_value resolution);
typedef napi_status (*napi_reject_deferred_fn)(napi_env env, napi_deferred deferred,
                                               napi_value rejection);
typedef napi_status (*napi_create_error_fn)(napi_env env, napi_value code, napi_value msg,
                                            napi_value* result);
typedef napi_status (*napi_create_async_work_fn)(
    napi_env env, napi_value async_resource, napi_value async_resource_name,
    napi_async_execute_callback execute, napi_async_complete_callback complete, void* data,
    napi_async_work* result);
typedef napi_status (*napi_queue_async_work_fn)(napi_env env, napi_async_work work);
typedef napi_status (*napi_delete_async_work_fn)(napi_env env, napi_async_work work);
typedef napi_status (*napi_create_double_fn)(napi_env env, double value, napi_value* result);
typedef napi_status (*napi_create_object_fn)(napi_env env, napi_value* result);
typedef napi_status (*napi_get_value_string_utf8_fn)(napi_env env, napi_value value, char* buf,
                                                     size_t bufsize, size_t* result);
typedef napi_status (*napi_get_value_double_fn)(napi_env env, napi_value value, double* result);
typedef napi_status (*napi_get_value_int64_fn)(napi_env env, napi_value value, int64_t* result);
typedef napi_status (*napi_get_value_bool_fn)(napi_env env, napi_value value, bool* result);
typedef napi_status (*napi_create_buffer_fn)(napi_env env, size_t length, void** data,
                                             napi_value* result);
typedef napi_status (*napi_get_null_fn)(napi_env env, napi_value* result);
typedef napi_status (*napi_get_named_property_fn)(napi_env env, napi_value object,
                                                  const char* utf8name, napi_value* result);
typedef napi_status (*napi_get_array_length_fn)(napi_env env, napi_value value, uint32_t* result);
typedef napi_status (*napi_get_element_fn)(napi_env env, napi_value object, uint32_t index,
                                           napi_value* result);
typedef napi_status (*napi_create_array_fn)(napi_env env, napi_value* result);
typedef napi_status (*napi_set_element_fn)(napi_env env, napi_value object, uint32_t index,
                                           napi_value value);

typedef struct napi_threadsafe_function__* napi_threadsafe_function;
typedef void (*napi_threadsafe_function_call_js)(napi_env env, napi_value js_callback,
                                                 void* context, void* data);
typedef napi_status (*napi_create_threadsafe_function_fn)(
    napi_env env, napi_value func, napi_value async_resource, napi_value async_resource_name,
    size_t max_queue_size, size_t initial_thread_count, void* thread_finalize_data,
    napi_finalize thread_finalize_cb, void* context, napi_threadsafe_function_call_js call_js_cb,
    napi_threadsafe_function* result);
typedef napi_status (*napi_call_threadsafe_function_fn)(napi_threadsafe_function func, void* data,
                                                        int mode);
typedef napi_status (*napi_release_threadsafe_function_fn)(napi_threadsafe_function func,
                                                           int mode);
typedef napi_status (*napi_get_undefined_fn)(napi_env env, napi_value* result);
typedef napi_status (*napi_call_function_fn)(napi_env env, napi_value recv, napi_value func,
                                             size_t argc, const napi_value* argv,
                                             napi_value* result);
typedef napi_status (*napi_get_buffer_info_fn)(napi_env env, napi_value value, void** data,
                                               size_t* length);
