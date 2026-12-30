# WindowRec native layer (C++)

This directory is the beginning of the C++ port of the Windows-only native pieces of
`crates/compositor/src` that Go cannot express (COM/D3D11/DXGI/DirectWrite, FFmpeg
libav*, ONNX Runtime). Go owns the CPU geometry/timeline/cursor logic and talks to this
layer through cgo; the Electron add-on links the same native code.

Ported so far:

- `d3d_windows.h` / `d3d_windows.cpp` — port of `d3d_windows.rs`: D3D11 device creation
  (FEATURE_LEVEL 11_1 with 11_0 fallback), hardware→WARP `CreateAuto` fallback with
  actionable diagnostics, cached `Probe`, `VIDEO_SUPPORT|BGRA_SUPPORT` flags,
  `ID3D11VideoDevice`/`ID3D11VideoContext` checks for the hardware backend, and
  `ID3D11Multithread::SetMultithreadProtected(TRUE)` verification.

- `shared_ring.h` / `shared_ring.cpp` — port of `shared_frames.rs`'s Windows `SharedRing`:
  D3D11 event query, dimension-cached per-slot shared textures
  (`R8G8B8A8_UNORM`, render-target + shader-resource binds, shared NT handle, no
  keyed mutex), `CopyResource`/`End`/`Flush`, cancellable 500 ms GPU wait via
  `GetData(DONOTFLUSH)`, move-only handle RAII and 8-slot ring.

- `compositor_cursor.h` / `compositor_cursor.cpp` — upright cursor sprite slice:
  `CursorPlacement`, `CursorSpriteDst` hotspot anchoring, mode-7 `CursorSpriteCB`
  (tilted returns false for the separate plane renderer), aspect-preserving
  `DrawCursorSprite` with t2 sprite bind.

- `compositor_annotations.h` / `compositor_annotations.cpp` — `draw_annotations`
  loop: `[start,end)` + privacy-kind filtering, one RT→`ann_copy` copy +
  `GenerateMips` when any visible blur is present, anchor→dst mapping, and
  figure/blur/image/text dispatch with cached-image/text lookups, error logging,
  and t2 unbind; returns drawn-layer count.

- `compositor_background.h` / `compositor_background.cpp` — port of
  `parse_hex`, `wallpaper_motion_slots`, `gradient_layer`, `draw_webcam_bg`:
  CSS hex/rgb/rgba/transparent parser, motion slots (120 s wrap, index/aspect),
  4-knot premultiplied gradient reduction/clamp/padding, webcam bubble solid /
  gradient / cover-fit image backgrounds with cached-image fallback to black.

- `annotation_text.h` / `annotation_text.cpp` — text annotation rendering:
  `TextSpecCacheKey` FNV-1a over pixel-affecting fields, per-annotation SRV cache
  + `TextRasterizer` fallback, whitespace skip, entrance/exit animation
  transform and scale around centre, RTL reveal quad, mode-11 premultiplied draw.

- `annotation_helpers.h` / `annotation_helpers.cpp` — annotation rendering
  helpers: arrow viewBox segment tables + uniform meet local geometry/scaled
  half-stroke, `object-contain` image fit, privacy-mask mode-10 warp fields,
  GPU draws for figure (mode 9), image (mode 7), blur/mosaic (mode 10).

- `text_anim.h` / `text_anim.cpp` — port of `text_anim.rs`: animation reference
  height/durations, entrance/exit schedule with shared proportional shrink,
  ease-out-cubic/back curves, fade/rise/pop/slide-left/typewriter/pulse states,
  UAX #9 first-strong RTL detection with isolate skipping, typewriter reveal
  dst/src quad (LTR and RTL).

- `addon_bridge.cpp` + `napi_min.h` — first Go↔Electron N-API addon scaffold:
  dynamically resolves N-API symbols from the host executable (no `node.lib`),
  exports `napi_register_module_v1` with `goBridgeVersion`, `goBridgeLoaded`,
  `probeBackend`, `segmentationRuntimeAvailable`, `createMp4ExportControl`,
  `cancelMp4Export`, `createGifExportControl`, `cancelGifExport` (atomic
  Running/Cancelled/Committed control boxes with N-API external finalizers),
  plus with `FFMPEG_DIR` set async `loudnessGainDb` + `remuxSeekable` (libuv
  async work + promises), and the real numeric-id live contract: `createView(rect,
  screenPath, webcamPath, cursorPath)`, `setRect`, `readFrame`, `setSharedFrames`,
  `readSharedFrame`, `releaseSharedFrame`, `setParam`, `setPlaying`, `presentTime`,
  `setScene`, `setActiveClip`, `destroyView` (plus `fatalError` diagnostic);
  loads `windowrec_go_bridge.dll` beside the addon or from
  `WINDOWREC_GO_BRIDGE_DLL`, resolves `WindowrecBridgeVersion` from Go. Built by
  `npm run build:bridge` (`scripts/build-native-bridge.mjs`) as
  `windowrec_bridge.node` + `windowrec_go_bridge.dll` in
  `electron/native/compositor-view/build/`. Verified in both Node and Electron:
  `goBridgeLoaded=true, goBridgeVersion=1, probeBackend=hardware`; export
  controls cancel true; async `loudnessGainDb` → 0 on silent MP4 and
  `remuxSeekable` → `{packets:58, streams:2, wallS:0.0074}` writing an MKV.
  - `exportMulti(clips, outPath, sceneJson?, params?, onProgress?, control?)` —
    async MP4 export: parses clip list/params, decodes each trimmed clip,
    composes screen + webcam through the preview compositor, converts RGBA→NV12,
    encodes H.264/H.265 via `Mp4ExportSink`, honors cancel control
    (`MP4_EXPORT_CANCELLED`, removes output), resolves ExportStats. Clip audio
    is decoded per clip via `DecodeClipAudioWindow`, gain-adjusted with the
    clip file's cached `LoudnessGainDbCancellable`, conformed to rendered frame
    duration and encoded to AAC. `audioTracks` from the scene are mixed on the
    programme timeline: trimmed decode, gainDb, voiceover loudness normalization,
    linear fade-in/out, additive placement, final clamp. `clickSound` hits mix
    `downPath`/`upPath` PCM (0.5 s windows) at programme `timeSec` with hit gain.
  - `exportGif(clips, outPath, sceneJson?, params?, onProgress?, control?)` —
    async GIF export via Go bridge GIF sessions (`WindowrecGifStart`/`AddFrame`/
    `Finish`/`Abort` in `go/bridge/gif.go` using `go/gif` palette/change/LZW
    encoder); params width/height/fps/loopCount/dither; frames sampled on the
    output fps grid; cancel rejects `GIF_EXPORT_CANCELLED` and removes output.
  - `renderFrames(clips, sceneJson, fps, frames, maxWidth)` — maps timeline
    frame indices to clip/source times, composites each requested frame at the
    scene output size (scaled/even-rounded to maxWidth), encodes JPEG via
    `jpeg_encode` (`EncodeJpegRgba`, FFmpeg MJPEG), resolves
    `[{index,width,height,jpeg}]`; out-of-range indices are skipped.
  - MP4 and GIF exports both sample clips on the `sourceStart + k / outFps`
    grid (not source cadence).
  Real live path verified in Electron on a colorful `testsrc2` H.264 clip:
  `createView({320x180}, screenPath)` → id 1, `readFrame` → gen 3, 320×180,
  230400 bytes, 178 distinct sampled byte values; `destroyView` clean. Preview
  shader subset compiles in ~9.4 s on first view. `exportMulti` in Electron wrote
  a 115849-byte MP4 (31 frames, 1.033 s, wall ~12 s incl. shader compile);
  ffprobe read back h264 320×180, 31 frames; cancelling rejected
  `MP4_EXPORT_CANCELLED` and left no file. With a 440 Hz AAC source clip,
  `exportMulti` wrote 146654 bytes; ffprobe read h264 320×180/1.033 s + AAC
  48000 Hz stereo/1.033 s; volumedetect mean −18.1 dB, max −13.7 dB. Scene
  test in Electron with `#FF0000` background + half-screen rect: outside pixel
  `255,0,0`, inside screen pixel `0,15,255`; scene_config smoke passed 8/8
  (incl. `layoutByClip` fallback + circle radius).
  `exportGif` in Electron (160×90, 10 fps, 0..0.5 s clip): 5 frames, wall 4.97 s,
  duration 0.5 s, 22364 bytes, header `GIF89a`; ffprobe read gif 160×90,
  5 frames, 0.5 s; cancel rejected `GIF_EXPORT_CANCELLED` and left no file.
  `renderFrames` in Electron for frames `[0,2,4,9]` (10 fps, 0.5 s clip, scene
  output 320×180, maxWidth 160) returned 3 JPEGs (index 0/2/4, 160×90, 1788–
  1909 bytes, `ff d8` SOI); ffprobe read the saved frame as `mjpeg 160x90`.
  Cursor overlay test in Electron (red background, half-screen rect, cursor at
  0.9/0.9, size 2): 14 near-white cursor pixels at the mapped position, bg
  `255,0,0`; paused view create→frame→destroy completed cleanly. Gradient
  background test (#FF0000→#0000FF, 90°): left pixel `239,0,16`, right pixel
  `16,0,239`; destroy clean. `layoutRegions` transition smoke passed 9/9
  (start rect, midpoint .25/.25 + webcam .375, post-region fallback); zoom smoke
  passed 10/10 (`scale=2`, focus .75/.25 → src `.5,0,1,.5`, other clip identity,
  early ease-in < 1.2). Text annotation test in Electron (frame-space "HELLO",
  Arial bold, white on black): 2394 near-white pixels in the text box, bg
  `0,0,0`, destroy clean; scene smoke 12/12 incl. annotation window/clip
  filtering and figure fields. Figure arrow test in Electron (up-right, #00FF00,
  stroke 8 on black): 838 green pixels in the arrow box, bg `0,0,0`, destroy
  clean. Scene smoke 13/13 incl. blur fields. Mosaic blur test in Electron
  (whole frame, blockSize 50, black tint): unique colours collapsed to 16;
  destroy clean. Scene smoke 14/14 incl. audioTracks parse. Voiceover export
  test in Electron (silent 0.5 s screen clip + `audioTracks` sine, voiceover):
  5 frames, 45219 bytes; ffprobe h264 0.5 s + aac 48000 Hz stereo 0.5 s;
  volumedetect mean −18.7 dB, max −14.6 dB. Scene smoke 15/15 incl. clickSound.
  Shared-ring test in Electron: `setSharedFrames` true, `readSharedFrame`
  gen 1 slot 0 320×180 handleLen 8, release + readback fallback 320×180,
  destroy clean. Precompiled preview shaders: live test frame 11 rendered
  without runtime shader compile. Progress test in Electron: exportMulti and
  exportGif callbacks fired (calls `[1]` under 100 ms throttle; MP4 5 frames /
  0.66 s, GIF 5 frames / 0.17 s). Scene smoke 16/16 incl. crop+180 rotation.
  Segmentation build verified in Node: `segmentationRuntimeAvailable=false`,
  `segmentFrame` is a function and rejects missing model with
  `segmentation model is missing: ...`.

- `compositor_output.h` / `compositor_output.cpp` — port of `compose_frame_mb`,
  `rgb_to_nv12`/`rgb_to_nv12_scaled`, `render_nv12`, `ensure_resize_target`,
  `blit_resized`, `readback_resized`/`readback_direct`, `nv12_source`,
  `read_nv12_scaled`: temporal-supersampling accumulator pass, full/half-res
  Y/UV conversion, cached resize RGBA/NV12 targets + staging textures, tx-
  bilinear blit, even-rounded odd-size readback crop, direct RT readback,
  NV12 GPU copy + row-pitched CPU readback.

- `compositor_shadows.h` / `compositor_shadows.cpp` — port of `draw_shadow`,
  `draw_quad_shadow`, `shadow_mask_fields`, and the math fallback cursor:
  upright mode-2 spread/offset shadow, tilted mode-12 quad shadow from projected
  corners with mask slot fields, `ScreenMask` local-px conversion, mode-4 cursor
  dot/ring rect geometry.

- `compositor_webcam.h` / `compositor_webcam.cpp` — port of
  `capture_webcam_rgb`/`set_webcam_mask`/`clear_webcam_mask`: cached RGBA
  capture target + READ staging sized to model input, full-frame mode-0 draw,
  copied RGBA→RGB8 rows, R8 dynamic mask texture + SRV with per-row pitch upload,
  dimension validation, deterministic/failed mode state.

- `image_decode.h` / `image_decode.cpp` — WIC PNG/JPEG/etc decode for wallpaper,
  annotation, data-URI and effect images: COM init once, WIC factory, stream
  from memory or filename, decoder frame → BGRA converter → RGBA channel swap;
  `LoadImagePixels` honours the data-URI-first rule.

- `compositor_images.h` / `compositor_images.cpp` — port of `rgba_srv`,
  `cached_image`/`load_image_srv` and the shader-fx image cache: base64 data-URI
  decode, immutable RGBA8 texture + SRV upload, `LruEvictions` (oldest-first,
  protecting ticks >= frame start, stopping above budget when only protected
  entries remain), `ImageCache::BeginFrame`/`GetOrLoad` with loader hook and
  per-touch ticks, `FxImageCache` (clear at 16 entries, cache failures as
  nullopt).

- `compositor_layers.h` / `compositor_layers.cpp` — port of `text_layer`,
  `apply_shader_effect`, `draw_image_bg`/`draw_image_in`: lazy text-layer RGBA
  target cache, cover-fit UV crop (`ImageCoverUv`), mode-6 image layer with
  rounded radius and caller-supplied motion slots/animation, effect pass that
  uploads `FxContext` + params cbuffers (with image dims), copies dst into
  `ann_copy`, binds shader vs/ps/t0/t4/t5/s1/b2/b3, draws 3, unbinds, and rebinds
  main compose state.

- `compositor_passes.h` / `compositor_passes.cpp` — port of `fill_dof_pyramid`
  and `fill_footage_copy`: `DofPyramidLevels` (min 5, bit width), `FootageCopyPx`
  (abs cut * tex px, rounded, clamped 1..4096), cached mipmapped DOF target
  recreation, mode-0 full-UV/full-cut draws, t5/t4 unbind before render target,
  main compose-state rebind, `GenerateMips`, footage cache reuse.

- `compositor_draw.h` / `compositor_draw.cpp` — port of the draw-pass slice:
  `ComposePass` resource view, `BackgroundBlurSteps` (0.5 → 3 levels/offset 2.2),
  `UploadCb` (LayerCB WRITE_DISCARD map + VS/PS b0 bind), `FsPass` (single
  triangle, blend-none, PS SRV t0, viewport, `fx`, draw 3 + unbind),
  `DrawLayer` (psMain/psModels selection, draw 4), `DrawVideo` (Y/UV t0/t1,
  range cbuffer b1 from full-range cache), `DrawSolid`, `BlurBg` (dual-Kawase
  down/up chain over rt/half/quarter/eighth according to amount), and
  `BeginImageFrame` tick rule.

- `compositor_surface.h` / `compositor_surface.cpp` — port of
  `compositor_windows.rs`'s `nv12_srvs`/`tex_dims`/`bind_compose_state`/`begin`:
  `Nv12SrvCache` keyed by decoder texture pointer with size/format validation,
  private default copy texture (`BIND_SHADER_RESOURCE`), R8/R8G8 plane SRV
  creation, per-call `CopySubresourceRegion` from the frame's subresource slice,
  full-range Y-view set tracking, `TexDims` via `GetDesc`, `Clear`; free
  `BindComposeState` (main RT, full viewport, VS/PS, sampler slot 0, triangle
  strip, premultiplied blend) and `BeginCompose` (+ clear).

- `compositor_state.h` / `compositor_state.cpp` — `LayerCB` (176 bytes, HLSL
  cbuffer Layer + `NeedsModels`) and `FxContext` (208 bytes) layouts,
  `MakeCoreStates`: linear clamp sampler, dynamic LayerCB / shader-fx context /
  512-byte params constant buffers, immutable limited/full range `Source`
  buffers, premultiplied-alpha / none / weighted-additive blend states, scissor
  rasterizer state; `UploadBytes`/`UploadLayerCB`/`UploadFxContext`
  WRITE_DISCARD map+copy helpers.

- `compositor_targets.h` / `compositor_targets.cpp` — port of
  `compositor_windows.rs`'s `normalize_render_size`, `make_targets`,
  `make_rgba_cache_target`: even-rounding render size, RGBA8 render target +
  RTV/SRV, CPU staging, NV12 target with R8/R8G8 render-target views, half-res
  blur ping-pong, quarter/eighth Kawase targets derived from render size,
  full-res trail target, motion-blur accumulator, mipmapped annotation copy,
  reusable RGBA target helper.

- `shaders.h` / `shaders.cpp` + `shaders.hlsl` — compositor shader set copied
  from `crates/compositor/src/shaders.hlsl`; `CompileCompositorShaders(device, hlsl)`
  builds all ten stages via `D3DCompile` at optimization level 3 (`vs_main`,
  `ps_main`, `ps_main` with `LAYER_MODELS=1` as `psMainModels`, `vs_fs`, `ps_y`,
  `ps_uv`, `ps_blur`, `ps_tex`, `ps_kawase_down`, `ps_kawase_up`), creates the
  D3D11 vertex/pixel shader objects, and surfaces the FXC log on failure.

- `decoder.h` / `decoder.cpp` — port of `pipeline_windows.rs`'s `Decoder`:
  FFmpeg open/find-stream/best-video, decoder allocation, H.264 baseline profile
  mismatch allowance, D3D11VA eligibility (H.264 8-bit 4:2:0 / unknown format),
  D3D11VA hwdevice context using the compositor device, custom `get_format` with
  `BIND_DECODER|SHADER_RESOURCE` frames-context pool (`initial_pool_size=32`) or
  software fallback, software `CpuFrames` axis for non-hardware codecs/CPU
  backend, `Next`/`Present`/`ReceiveInto`, `PeekNextTimeSec`/`CommitPeek`
  (Eof/Unknown/At), `CurFrame`, `Rewind`, `SeekKeyframe`, `SeekTo` (fast
  same/forward path within 0.5s + indexed backward/forward decode), `SeekToOrLast`,
  `CurTimeSec`, `Fps`, stream/container duration cover, `ProbeFrameCount`
  (nb_frames/duration×fps/360 fallback), `DecodeFrameN` nth-frame D3D11VA
  harness (H.264-only, clone returned), RAII open-resource guard
  and destructor cleanup.

- `cpu_frames.h` / `cpu_frames.cpp` — port of `cpu_frames_windows.rs`: swscale
  context cache keyed by (w,h,srcFormat,full-range) with POINT at equal size,
  full-range source setup (`src_range=1`, `dst_range=0` before `sws_init_context`),
  reusable NV12 AVFrame allocation, dimension-rounded dynamic NV12 D3D11 texture
  (`WRITE_DISCARD`, shader-resource bind), row-pitched Y/UV upload, presentation
  AVFrame (`data[0]` texture, `data[1]` null slice 0, visible width/height,
  `AV_PIX_FMT_D3D11`, pts copied), borrowed-pointer cleanup.

- `compositor_misc.h` / `compositor_misc.cpp` — port of `blit_to`, `dump_raw`,
  `dump_nv12`, `clear_srv_cache`: external-RTV viewport blit via `ps_tex`,
  tightly-packed RGBA raw dump, staging NV12 Y+UV raw dump, decoder SRV-cache
  reset.

- `live_frames.h` / `live_frames.cpp` — port of `live.rs` frame delivery and
  `shared_frames.rs` SlotBook: round-robin claim, ready-frame stale drop,
  take-newer-generation into held list, slot/gen release, 1 s lost detection;
  `FrameStore` latest RGBA frame publish/take-sinceGen without copy when idle.

- `cursor_sample.h` / `cursor_sample.cpp` + `cursor_sprite.h` / `cursor_sprite.cpp` —
  cursor overlay: Go bridge `WindowrecCursorSample` (cached `cursor.Load`,
  `At`/`VisibleAt`/`OpacityAt`) sampled per frame from `<screen>.cursor.json`,
  mapped through the screen layout rect; procedural arrow RGBA sprite uploaded
  via `RgbaSrv` and drawn with `DrawCursorSprite` (mode 7) in preview, MP4, GIF
  and renderFrames.

- `scene_config.h` / `scene_config.cpp` — minimal scene JSON parser + layout
  resolution: background color, gradient (stops/offsets/angle via
  `GradientLayer`), image wallpaper (WIC load + `ImageCache` + cover-fit
  `DrawImageIn`), layout preset (`dual-frame`, `vertical-stack`,
  `no-webcam`, default PiP), explicit `screenRect`/`webcamRect`, `layoutByClip`
  per-clip resolved layouts (selected by active clip index), `layoutRegions`
  per-source-time regions with smoothstep transitions (`transitionStartSec` /
  `transitionSec`, `fromLayout` → `layout` refpts + radius interpolation,
  coalesce/collapse when a camera rect appears/disappears), `zoomRegions`
  (clip/source window, spring ease-in/out strength, dominant region, scale +
  focus → screen `src` crop, cursor reprojected through the zoom window,
  underTrim hard gate), `annotations` filtered by active clip/source window
  and sorted by zIndex (text via `TextRasterizer`/`DrawTextAnnotation` with
  frame/screen space, colors, font style/align, animation; image via
  `ImageCache` + `DrawImageIn`; figure arrows CPU-rasterized from the
  `ArrowSegmentsViewbox` geometry with anti-aliased round stroke + CSS color and
  drawn via `DrawImageIn`; blur/mosaic privacy masks via mode 10 using the
  mip-mapped `ann_copy` copy of the composed RT, zoom-mapped rects, oval/rect
  mask, tint); radius fracs
  relative to each box's own short side, `webcamShape` circle/square/rectangle/
  rounded, webcam mirror, output size; feeds `PreviewLayout` into preview +
  export compositing.

- `shared_ring` + `LiveView` — `setSharedFrames(id, true)` now lazily creates
  `SharedRing` on hardware, claims `SlotBook` slots, copies the composed RT into
  the shared slot, and publishes `{gen,slot,handle,width,height,clipIndex,
  sourceTimeSec}` for `readSharedFrame` (8-byte NT handle Buffer).
- Preview shaders are precompiled at build time by
  `native/tools/precompile_preview_shaders.cpp` into
  `native/preview_shaders_dxbc.inc`; `CreatePreviewShadersFromDxbc` creates
  the stages directly (removes ~9 s runtime FXC startup).
- `exportMulti`/`exportGif` accept `onProgress(frames)` via N-API threadsafe
  function (throttled ~10/s) and auto-pause/resume all live views through
  `PreviewPauseGuard`.
- Speed regions: exportMulti/GIF/renderFrames build piecewise `SpeedSpan`s per
  clip and map output frame grid → source time; exportMulti conforms clip audio
  per span with `StretchPcmWithAtempo` (linear-resample fallback). Verified:
  exportMulti 8 frames / 0.8 s, GIF 8 frames / 0.8 s, renderFrames `[0,4,7]`
  for `[0,4,7,8]`.
- 3D tilt: `zoomRegions[].rotation` (`left`/`iso` → -12/-18/-2°, `right` →
  -12/18/2°) scales by zoom strength; ports `RotatedQuadCornersPx` projection
  (perspective 1.6× min side, containment fit) and draws screen via shader mode
  8 with bbox corners/local quad/source UV. Export smoke: 3 frames / 0.3 s.
- Camera-fullscreen regions: active region suppresses screen and promotes
  webcam to full frame; frame chrome (`effects.frame`, dark/light) draws a
  rounded shell behind screen.
- Webcam effects: parses `webcamEffect` (mode transparent/blur/custom,
  blurIntensity, modelPath, background color/gradient/image); lazily loads
  `Segmenter`, captures webcam at 256×144 via `CaptureWebcamRgb`, uploads mask
  through `SetWebcamMask`, draws custom backgrounds with `DrawWebcamBackground`,
  and feeds shader mode-0 `fx.xy=1`, `fx.z` (1 cutout / 2 blur), `fx.w`
  intensity, mask bound at t3. Falls back to raw webcam when runtime/model is
  unavailable (verified export fallback: 3 frames).
- ONNX Runtime 1.27.1 C API headers vendored at
  `native/thirdparty/onnxruntime/include/` (pinned commit); `segmentation.cpp`
  now compiles into the addon and `segmentFrame(modelPath, rgba)` async export
  converts RGBA→RGB, loads `Segmenter`, runs `input_1`→`segment_back`, resolves
  a one-byte-per-pixel mask Buffer; rejects with clear errors when model or
  runtime is missing.
- `cropByClip` crops the screen source UV per clip; `rotationByClip: 180` flips
  the screen UV both axes.
- Modelled device frames: `laptop` / `phone` / `monitor` draw via shader mode
  17 using precompiled `LAYER_MODELS=1` `ps_main` variant; margins, thickness,
  shell radii, unit/perspective, body bbox and deck-angle metadata ported from
  framegeometry helpers; flat chrome retained for `window`/window-light/dark.
  Export smoke with laptop: 3 frames / 0.3 s.
- `crates/` and `.vite-cache` are removed; Windows build/addon packaging no
  longer references Cargo. Post-removal verified: `build-windows-compositor-addon.mjs`
  succeeds, staged `compositor_view.node` loads with stripped PATH
  (`probeBackend=hardware`, `goBridgeLoaded=true`, `exportMulti`/`segmentFrame`
  present). `npm run build-vite` passes (client + Electron main + preload).
- Remaining known limitation: WGSL custom shader-effect compilation
  (`checkShaderEffect` optional export absent, service reports "not checked")
  and exact modelled laptop/phone/monitor 3D shells (flat frame chrome + screen
  tilt currently used).
  `build-native-bridge.mjs` (no cargo): resolves `FFMPEG_DIR` from env or the
  crates pin, builds `windowrec_bridge.node` + `windowrec_go_bridge.dll`, copies
  them as `compositor_view.node` + Go bridge DLL into both
  `electron/native/compositor-view/build/` and
  `electron/native/bin/win32-x64/`, and copies FFmpeg DLLs into the arch bin.
  Verified by requiring the staged `compositor_view.node` (full contract,
  `goBridgeVersion=1`, `goBridgeLoaded=true`).

- `live_view.h` / `live_view.cpp` — live preview render thread: creates the
  D3D11 device + preview shader subset, opens screen/webcam `Decoder`s, handles
  `presentTime`/`setActiveClip`/`setRect`/playing/pause, composes full-screen
  NV12 video + webcam PiP through `DrawVideo`, reads RGBA back to `LiveState`.
  Without FFmpeg the thread reports a fatal error instead of rendering.

- `live_state.h` / `live_state.cpp` — port of `LiveView`/`Shared` state that does
  not need the GPU: preview rect, playing/time/active-clip/scene(JSON dirty)
  requests, republish/stop/fatal flags, inspector bool/number/string parameter
  mapping (`ParseHexColor`, `WebcamShapeCode`), latest-frame and shared-slot
  delivery via `FrameStore`/`SlotBook`.

- `mp4_export.h` / `mp4_export.cpp` — port of `run_multi_inner`'s mux/encode
  sink: opens VideoEncoder + MP4 output context, video stream params/time base,
  AacEncoder audio stream before header, avio + write_header, hardware frame send
  via `av_hwframe_get_buffer` + NV12 callback, software send via
  `SendComposited`, `drain_encoder` loop (EAGAIN/EOF stop, stream index,
  duration<=0 → 1, timestamp rescale, interleaved write, unref), video flush,
  final audio encode, trailer, RAII cleanup.

- `video_encoder.h` / `video_encoder.cpp` — port of `pipeline_windows.rs`'s
  `VideoEncoder`/`ExportCodec`: H.264/H.265 candidate lists (AMF/NVENC/QSV/MF and
  libopenh264/libkvazaar) rotated for CPU backend, `WINDOWREC_EXPORT_ENCODER`
  forcing with refusal collection, `avcodec_open2` probing with
  `AV_CODEC_FLAG_GLOBAL_HEADER`, BT.709 color tagging, D3D11 `hw_frames_ctx`
  zero-copy attach, parser/encoder frame allocation, `Send` (D3D11 transfer or
  direct), `SendComposited` readback callback, NV12→YUV420P deinterleave,
  writable-buffer handling and pts propagation, RAII cleanup; `EncoderHwFrames`
  builds the D3D11VA encoder hwdevice + NV12 frame pool (`DECODER|SHADER_RESOURCE`,
  initial pool 32) from the compositor device for zero-copy hardware encodes.

- `audio_filter.h` / `audio_filter.cpp` — port of `audio.rs`'s `avfilter_atempo_stretch`:
  `AtempoFactors` (0.5–100 stages, cap 8), `abuffer → atempo… → abuffersink`
  graph pinned to 48 kHz stereo interleaved `flt` with sink `sample_fmts=flt`,
  `AtempoPrimeTailFor` silence priming, 4096-sample feed chunks with drain
  interleaved, produced-sample accounting vs kept samples, format/channel
  assertions, second corrected pass (`target + shortfall + 64`) with corrected
  speed/factors/tail, nullopt fallback to WSOLA on any failure or short output,
  RAII graph/frame cleanup.

- `aac_encoder.h` / `aac_encoder.cpp` — port of `audio.rs`'s `AacEncoder`:
  opens the `aac` encoder at 48 kHz f32 planar (L,R) stereo / 256 kb/s, adds a
  stream before the muxer header, copies params/time base, slices PCM into
  encoder frames (1024 fallback), zero-pads the tail, sets sample-unit pts,
  sends and drains packets through `av_interleaved_write_frame` with timestamp
  rescale, flushes with a null frame, RAII frame/codec/packet cleanup.

- `audio_loudness.h` / `audio_loudness.cpp` — port of `LoudnessMeter`,
  `measure_file_loudness`, `loudness_gain_for`/`loudness_gain_db`: BS.1770-4
  K-weighting filters per channel, 100 ms step accumulation, 400 ms gating
  blocks with -70 absolute / -10 relative gates, 60 s windowed whole-file
  measurement, -16 LUFS target with +12 dB boost cap, per-process cache keyed by
  path/size/mtime, cancellable variant, silence/unreadable → 0 dB.

- `audio_decode.h` / `audio_decode.cpp` — port of `audio.rs`'s FFmpeg audio window
  decoder: opens every audio stream (skips undecodable ones, errors only when tracks
  exist but none decode), one backward seek on the first audio track + decoder
  flush, single demux pass routed to per-track decoders, `AVERROR_EOF`/`EAGAIN`
  draining, per-track SWR resampler to 48 kHz f32 planar stereo (TSTP input layout
  with fallback, delay flush at EOF), best-effort PTS origin tracking, window end
  detection (`more` flag), cancellation checks throwing `ExportCancelled`,
  single-track allocation reuse via `TrimDecodedWindow`, otherwise origin-aligned
  `MixAlignedTracks`; RAII cleanup of format/packet/frame/codec/SWR.

- `segmentation.h` / `segmentation.cpp` — port of `segmentation.rs`'s native side:
  dynamic ONNX Runtime C API loading via `OrtGetApiBase` from `ORT_DYLIB_PATH`
  (header-only at build time, `-DONNXRUNTIME_DIR=...`), env/session options
  (`intra_op=2`, `inter_op=1`, `ORT_ENABLE_ALL`), CPU memory info, reusable
  256×144×3 float input scratch, `input_1`→`segment_back` run, output element
  count check, 0..1 clamp → 255 mask conversion, RAII cleanup of all Ort handles.

- `shader_dxbc.h` / `shader_dxbc.cpp` — port of `shader_fx.rs`'s Windows
  `d3d_compile`/`compiled_fx` path: `D3DCompile` with `D3DCOMPILE_OPTIMIZATION_LEVEL3`
  for `fx_vs`/`vs_5_0` and `fx_fs`/`ps_5_0`, error-log blob surfaced in the
  thrown exception, returns DXBC bytes (WGSL parse/validate/HLSL translation via
  naga is still Rust-side).

- `text_windows.h` / `text_windows.cpp` — port of `text_windows.rs`: Direct2D/DirectWrite
  rasterizer on a B8G8R8A8 D3D11 render-target texture (premultiplied alpha, 96 dpi),
  private `IDWriteFontCollection1` built from `WINDOWREC_FONTS_DIR` `.ttf/.otf` files
  with system-font fallback, RTL detection + horizontal/paragraph alignment,
  underline, plate padding/radius via `text_plate` box model, background rounded
  rect, and SRV creation.

- `validate.h` / `validate.cpp` — port of `export_control.rs`'s FFmpeg validation:
  best video stream lookup, decoder setup, packet/frame loop that decodes
  discard-marked preroll without accepting it, skips interleaved audio packets,
  drains delayed frames at EOF, checks a cancellation predicate every
  iteration, returns first-only existence or complete displayable-frame count,
  RAII cleanup on all paths.

- `remux.h` / `remux.cpp` — port of `remux.rs`: FFmpeg stream-copy remux into
  the Matroska muxer (keeps video/audio/subtitle streams, clears `codec_tag`,
  rescales timestamps, `pos = -1`), RAII cleanup on every path, writes the
  trailer even on a truncated stream, returns packet/stream/wall-time stats.
  Built when `-DFFMPEG_DIR=...` points at an FFmpeg dev tree.

Build (Visual Studio/MSVC + Windows SDK + CMake; CMake is not installed on the
current machine):

```powershell
cmake -B build-native -S native -DFFMPEG_DIR=C:\path\to\ffmpeg-dev
cmake --build build-native --config Release
```

### Verified build (MSYS2 UCRT64 g++ 15.2.0)

Installed at `C:\msys64\ucrt64\bin\g++.exe`; `d3d_windows.cpp`, `shared_ring.cpp`,
`text_windows.cpp`, and `shader_dxbc.cpp` compile cleanly with
`-std=c++17 -DUNICODE -D_UNICODE -DNOMINMAX -DWIN32_LEAN_AND_MEAN -D_WIN32_WINNT=0x0A00 -I native -c`.
A scratch smoke executable linked with `-ld3d11 -ldxgi -ld2d1 -ldwrite -ld3dcompiler -lole32 -luuid -ldxguid`
and ran successfully: DXBC `fx_vs`/`fx_fs` compiled (492/452 bytes), hardware
D3D11 device (feature level 11_1), `SharedRing::Write` produced a shared NT
handle, and `TextRasterizer::Rasterize` produced a shader-resource view.

Also verified against the real FFmpeg 8.1 headers/libraries (extracted from the
MSYS2 UCRT64 package into a temp dir, not installed system-wide):
`remux.cpp`, `validate.cpp`, `aac_encoder.cpp`, `audio_filter.cpp`,
`audio_decode.cpp`, `video_encoder.cpp`, `cpu_frames.cpp`, and `decoder.cpp`
compile, link into smoke executables, and run (AtempoFactors, empty-PCM fallback,
opening an H.264 encoder + sending five composited frames + flush, converting a
synthetic YUV420P frame through swscale to an uploaded NV12 D3D11 texture, and
opening a real H.264 MP4 with D3D11VA decoding: fps=30, duration=2s, first frame
at 0s, peek 0.2s/commit, seek 0.5s, rewind 0s, seek-to-last 1.96667s). Two fixes
came out of this: `aac_encoder.h` needs `<cstdint>`, and `audio_filter.cpp`
defines `__STDC_CONSTANT_MACROS` before including libavutil.

`shader_dxbc.cpp`, `shaders.cpp`, `compositor_targets.cpp`,
`compositor_state.cpp`, `compositor_surface.cpp`, `compositor_draw.cpp`,
`compositor_passes.cpp`, `compositor_layers.cpp`, `compositor_images.cpp`,
`image_decode.cpp`, `compositor_webcam.cpp`, `compositor_shadows.cpp`,
`compositor_output.cpp`, `text_anim.cpp`, `annotation_helpers.cpp`,
`annotation_text.cpp`, `compositor_background.cpp`, `compositor_annotations.cpp`,
and `compositor_cursor.cpp` also compile against the MinGW Windows/D3D headers;
all tested compositor modules passed GPU smoke tests
(`NormalizeRenderSize(1919,1081) -> 1920x1082`, 22/22 target resources,
64×48 mipmapped RGBA target, LayerCB=176/FxContext=208, 10/10 state objects,
mode-15 model selection, WRITE_DISCARD LayerCB upload, NV12 SRV copy/cache:
dims=640x360, stable Y/UV views, full-range toggle, RT bind/clear,
DrawSolid/DrawVideo/dual-Kawase BlurBg with blur(.5)=3/2.2 and blur(.1)=1/1.76,
DOF/footage copies: levels 5/4/1, px 64×36, clamp 4096, stable cache SRV,
layers/effect: cover UV, text layer, image draws, shader-effect pass with and
without image, and images: data-URI decode, LRU, RGBA SRV, frame-protected
cache with tick refresh, fx-image cache with failure caching, webcam capture
64×36 RGB8 readback + R8 mask upload/recreate/clear, shadows: mask fields and
mode-12/mode-2/mode-4 draws + cursor rect, output/readback: direct RT pixels,
Y/UV NV12 conversion, resized + odd-size readback, 3-frame motion-blur
accumulation). WIC decode also
ran successfully (`windowrec.png` → 1024×1024 RGBA, `trayTemplate.png` → 16×16).
compositor-style smoke tests; `video_encoder` additionally created a D3D11VA
encoder hw-frames pool (`hw=1 hwdev=1 frames=1`) and reopened `h264_qsv`;
loudness meter verified: 1 kHz stereo sine at amplitude 0.1 → -19.9933 LUFS,
gain 3.99331 dB; silence/null file → 0 dB. `DecodeFrameN` decoded frame 5 of the H.264 fixture as D3D11 320×180 (pts=2560).
`mp4_export_smoke` wrote a real 10-frame MP4 with `h264_qsv` + AAC and
`ProbeFrameCount` read back `frames=10`; `compositor_misc` verified blit and raw
dumps (RGBA 9216 bytes, NV12 3456 bytes). The
full `shaders_smoke` runtime
FXC pass for the 4,400-line shader set was stopped after >2 minutes; precompile
those to DXBC like the Rust `build.rs` does.

`segmentation.cpp` is **not yet compiled** here: no `onnxruntime_c_api.h`
(`ONNXRUNTIME_DIR`).

Still to port here: `pipeline_windows.rs` + `compositor_windows.rs`, `d3d_windows.rs`
texture/target helpers beyond device creation and the shared ring, `ffi.rs` bindings,
FFmpeg transcode/export jobs, and `shader_fx.rs` WGSL analysis + naga HLSL
translation (naga not present in C++ yet).
