# Go port of `crates/compositor`

Incremental Go port of the Rust compositor (`crates/compositor/src/*.rs`).
Run checks with:

```bash
cd go
go vet ./...
go test ./...
```

## Ported (verified against the Rust tests)

| Rust module | Go package | Status |
| --- | --- | --- |
| `config.rs` | `config` | done |
| `text_plate.rs` | `textplate` | done |
| `text_windows.rs` | `textplate` | partial (pure `TextSpec` cache key, plate rect clamp, UTF-16 `Wide`, RTL horizontal alignment mapping; DirectWrite rasterizer stays native) |
| `text_macos.rs` | `textplate` | partial (shared `TextSpec` cache key, CoreText `BlockLayout` frame/plate geometry, `CTAlignment`, padded plate sizing; CoreText rasterizer stays native) |
| `text_linux.rs` | `textplate` | partial (shared `TextSpec` cache key; cosmic-text rasterizer/atlas stays native) |
| `text_fonts.rs` | `textfonts` | done |
| `export_probe.rs` | `exportprobe` | done |
| `text_anim.rs` | `textanim` | done |
| `cursor_sdf.rs` | `cursorsdf` | done (CPU field; PNG decode) |
| `export_control.rs` | `exportcontrol` | partial (cancel state machine, staged publish, validated-MP4 wrapper with validation callback + pre-validate cancellation, POSIX mode/owner preservation; FFmpeg frame validation decode stays native) |
| `prism_mesh.rs` | `prismmesh` | done (tables generated from the Rust source) |
| `sculpt.rs` | `sculpt` | done (sculpted theme ids, boxes, Prism Glow mesh checks) |
| `regions.rs` | `regions` + `zoom` | partial (`regions`: geometry/speed/clocks/easing/arrows; `zoom`: zoom-state/chaining/fullscreen/cursor-alpha/dynamic tilt/click impact — needs camera+cursor) |
| `cursor.rs` | `cursor` | done (track load, interpolation, follow/dead-zone view cache, click pinning/bounce/impact, auto-hide, spring smoothing incl. `SmoothedWithBreaks`/`SmoothingGridBytes`/velocity restart) |
| `camera.rs` | `camera` | done (orbit camera, envelope fit, frame_window, quad, FollowAt/Fixed) |
| `audio_jobs.rs` | `audiojobs` | partial (bounded indexed job scheduler + abort/close, `DecodeAndStretchClipAudio` decode/conform/loudness orchestration with hooks; FFmpeg decode/loudness bodies stay native) |
| `audio.rs` | `audio` | partial (finish trim, true-peak limiter with tuned makeup, BS.1770 loudness meter, loudness gain, fades, duck curve, overlay, WSOLA time stretcher, `AtempoFactors`, `StretchPCMToLength`/clip speed conform, concat plan + boundary crossfade assembly, mixed-track alignment, click hits + `MixClickHits` decode hook, decoded-window trim, external-track placement/gain + voice-then-music ducked mixing with decode/loudness hooks; FFmpeg decode/encode/atempo filter stays native) |
| `scene.rs` | `scene` | done (full data model + JSON tags/defaults/legacy switches, layout sampling, `ForClipWindow`, `LayoutAt`, `ScreenTurned`, cursor chains/breaks, shader-effect types) |
| `timeline_walk.rs` | `timelinewalk` | partial (hold-semantics helpers, `WalkClipSegments`, decoder-driven `AdvanceDecoderTo`/`CatchUp`/`SeekClipStart`/`SeekBeforeGap` via `FrameDecoder`, `RenderedFrame.ToJPEG`, full `WalkTimeline` multiclip orchestration via `ExportDecoder`/`Compositor` interfaces incl. decoder reuse, availability clamp, clip scene windowing, cursor binding, speed segments, only-frame filtering; native FFmpeg decoder + GPU compositor implementations stay in C++) |
| `shared_frames.rs` | `sharedframes` | partial (`SlotBook` claim/publish/take/release/lost/clear + `SharedFrame`/`FramePosition`; D3D11 `SharedRing` stays native) |
| `segmentation.rs` | `segmentation` | partial (model constants, `RuntimeAvailable` env check, 30 Hz `RateLimiter`, `NormalizeRGB`/`MaskFromFloats`, overwrite-latest `SegmentationWorker` with close; ONNX Runtime session load/inference stays native) |
| `live.rs` | `live` | partial (pure helpers: hex colour, webcam seek/anchor/consume accumulators, should-draw-webcam, clip identity/find/resolve, cursor key/oriented track/serves/breaks/scene-for-clip, settle/hold timing, next clip, render-size normalize + preview contain size, `PausedPreviews` snapshot/restore, `SmoothedCursors` cache + smoothing worker scheduling + `PrefetchedCursor` advance, `InspectorParams` defaults/bool/num/str setters; Player decoder pool/live render thread/GPU publish stay native) |
| `gif_export.rs` | `gif` | partial (change diffing with tolerance + dither tiles, frame delays, loop count, params/stats, GIF89a writer + sub-blocks + trailer guard, LZW, delay hold/overflow carrier, median-cut palette, sorted nearest-palette search, plain + Floyd-Steinberg mapping, `FrameEncoder`, full `ExportGif` orchestration: staged publication, cancellation gates, worker pool, in-flight window, palette requantization, delay hold, progress/stats via `Readback`/`OpenDecoder`/compositor hooks; native GPU/FFmpeg implementations stay in C++) |
| `shader_fx.rs` | `shaderfx` | partial (WGSL v1 + image preludes extracted verbatim, `ModuleSource`, `CheckParams`, `FootageCopyPx`, `FxContext`/`FxFrameInputs`/`Context`/`Region`, cost tiers, `FxImage` loading (PNG/JPEG decode, EXIF orientation, premultiply, 4096-side triangle resize), params source/packing, keyframe sampling, spring, active effects, bounds, eviction, source hash; WGSL parsing/binding analysis, loop-cost walk, and WGSL/HLSL/MSL/SPIRV compile stay native) |
| `frame_geometry.rs` (`SpriteShape`, `MODEL_THICK`) | `framegeometry` + `cursorplan` | done CPU (all pure helpers/data/types/callbacks/planner methods ported; native GPU blend modes stay in the C++ layer) |
| Go↔Electron bridge scaffold | `bridge` (main package) | partial — c-shared DLL exports `WindowrecBridgeVersion`, GIF session exports (`WindowrecGifStart`/`AddFrame`/`Finish`/`Abort`/`LastError` in `bridge/gif.go`), and cursor sampling (`WindowrecCursorSample` in `bridge/cursor.go`, cached `cursor.Load` + `At`/`VisibleAt`/`OpacityAt`); `npm run build:bridge` / `build-windows-compositor-addon.mjs` build the bridge DLL and N-API `.node` (now staged as `compositor_view.node`) |

## Migration percentage (line audit, 2026-12-25)

- Rust `crates/compositor/src`: 63,243 lines across 42 files.
- Go tree: 24,313 lines; native C++: 10,378 lines.
- Weighted estimate: **~47% of the whole Rust tree** ported (cross-platform macOS/Linux native ~21,356 lines, 0%; shared/CPU ~29,100 lines ~85–90%; Windows native ~12,900 lines ~40%).
- Windows + shared only: **~70%** by lines, but not yet switchable because the main composer/orchestrator, pipeline/live, WGSL analysis and full N-API addon surface remain.

## Next up (pure CPU logic, no GPU/FFI)

1. `gif_export.rs` remainder (median-cut palette, index mapping + Floyd-Steinberg dither, LZW, GIF89a writer, changed-frame delay combining)
2. `frame_geometry.rs` remaining `FrameGeometry`/`plan_frame`, `ScreenMask`, device/frame callbacks, cursor placer/effect pointer
3. `shader_fx.rs` remaining analysis rules (needs WGSL parser/native shim), `FxImage` premultiply/resize
4. `timeline_walk.rs` decoder/FFmpeg loop once native decoder shim is defined

Native C++ layer (not Go): `remux.rs`, `ffi.rs`, `segmentation.rs`, audio
decode/stretch, GPU pipelines — all FFmpeg/ONNX/D3D11 FFI.

## GPU / native layer plan

Go has no first-class COM/D3D11/DXGI/DirectWrite bindings, so the GPU side
(`compositor_windows.rs`, `d3d_windows.rs`, `pipeline_windows.rs`, HLSL
bytecode, FFmpeg/ONNX decode) is being ported to C++ (Win32 + D3D11, compiled
with MSVC/CMake) and exposed to Go through cgo and to Electron through the
existing N-API addon (`compositor-view-napi`). The Go packages in this folder
own the CPU geometry/timeline/cursor logic and feed the C++ renderer.

Started in `../native/`: `d3d_windows.h/.cpp` (device creation, hardware→WARP
fallback + diagnostics, probe cache, D3D11 video device/context checks,
multithread protection), `shared_ring.h/.cpp` (D3D11 shared-texture ring),
`remux.h/.cpp` (FFmpeg stream-copy remux to seekable Matroska),
`validate.h/.cpp` (FFmpeg exported-video frame validation),
`text_windows.h/.cpp` (DirectWrite/Direct2D rasterizer),
`segmentation.h/.cpp` (ONNX Runtime C API session),
`audio_decode.h/.cpp` (FFmpeg multi-track audio window decoder),
`aac_encoder.h/.cpp` (FFmpeg AAC encoder),
`audio_filter.h/.cpp` (FFmpeg atempo filter graph),
`audio_loudness.h/.cpp` (BS.1770 meter + whole-file loudness gain),
`video_encoder.h/.cpp` (FFmpeg video encoder selection + send path),
`mp4_export.h/.cpp` (MP4 video+AAC mux/encode sink),
`live_frames.h/.cpp` (preview slot book + latest frame store),
`live_state.h/.cpp` (LiveView shared state + inspector params),
`scene_config.h/.cpp` (scene JSON layout/background subset),
`cpu_frames.h/.cpp` (SW decode frame → NV12 D3D11 texture),
`decoder.h/.cpp` (D3D11VA/software FFmpeg clip decoder),
`shaders.h/.cpp` + `shaders.hlsl` (compositor HLSL shader set),
`compositor_targets.h/.cpp` (compositor render-target allocation),
`compositor_state.h/.cpp` (CB layouts, sampler, blend/rasterizer state),
`compositor_surface.h/.cpp` (NV12 SRV copy/cache + compose state binding),
`compositor_draw.h/.cpp` (fs/layer/video/solid draws + dual-Kawase blur),
`compositor_passes.h/.cpp` (DOF pyramid + footage copy passes),
`compositor_layers.h/.cpp` (text layer, image covers, shader-effect pass),
`compositor_images.h/.cpp` (RGBA upload, LRU image cache, data-URI decode),
`image_decode.h/.cpp` (WIC PNG/JPEG decode to RGBA),
`compositor_webcam.h/.cpp` (webcam capture readback + R8 mask upload),
`compositor_shadows.h/.cpp` (shadow quads + math cursor draw),
`compositor_output.h/.cpp` (NV12/resize/readback + motion-blur accumulation),
`text_anim.h/.cpp` (annotation text animation state + RTL/reveal),
`annotation_helpers.h/.cpp` (arrow/image-fit/privacy fields + annotation draws),
`annotation_text.h/.cpp` (text spec cache key + animated mode-11 draw),
`compositor_background.h/.cpp` (color/gradient/motion slots + webcam background),
`compositor_annotations.h/.cpp` (annotation visibility loop + dispatch),
`compositor_cursor.h/.cpp` (upright cursor sprite placement + mode-7 draw),
`compositor_misc.h/.cpp` (external-RTV blit + raw NV12/RGBA dumps),
`shader_dxbc.h/.cpp` (D3DCompile HLSL→DXBC),
`CMakeLists.txt`, `README.md`. Verified with MSYS2 UCRT64 g++ 15.2.0: D3D device,
shared ring, text rasterizer, and DXBC compiler compile, link, and pass a smoke
run; the eight FFmpeg modules compile/link/run against extracted FFmpeg 8.1
headers/libraries (including opening an H.264 encoder, sending frames, uploading
a swscale NV12 frame to a D3D11 texture, and decoding/peeking/seeking a real
H.264 clip via D3D11VA); only ONNX Runtime remains unverified. The remaining native
modules (compositor/pipeline, renderer N-API bridge, WGSL analysis/compile) still live in Rust for now: Go has
no first-class COM/D3D11 support and the Electron addon must still ship a
native (C/C++) N-API layer.
