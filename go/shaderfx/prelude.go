// Auto-extracted from crates/compositor/src/shader_fx.rs — WGSL prelude text, exact.
package shaderfx

const PreludeV1 = `
struct FxContext {
    resolution: vec2<f32>,
    time: f32,
    aspect: f32,
    region: vec4<f32>,
    cursor: vec4<f32>,
    clicks: array<vec4<f32>, 4>,
    footage: vec4<f32>,
    camera: vec4<f32>,
    footage_corners: array<vec4<f32>, 2>,
    footage_aspect: f32,
    footage_warp: f32,
    image: vec4<f32>,
};
@group(0) @binding(0) var fx_frame: texture_2d<f32>;
@group(0) @binding(1) var fx_sampler: sampler;
@group(0) @binding(2) var<uniform> ctx: FxContext;
@group(0) @binding(4) var fx_footage: texture_2d<f32>;

fn frame(uv: vec2<f32>) -> vec4<f32> {
    return textureSampleLevel(fx_frame, fx_sampler, uv, 0.0);
}

// The recording itself at its own resolution, at a point of its surface (the space of
// fx_to_footage): no cursor, webcam, frame or background on it. Transparent outside 0..1.
fn footage(p: vec2<f32>) -> vec4<f32> {
    let inside = all(p >= vec2<f32>(0.0)) && all(p <= vec2<f32>(1.0));
    return select(vec4<f32>(0.0), textureSampleLevel(fx_footage, fx_sampler, p, 0.0), inside);
}

fn fx_px(n: f32) -> f32 {
    return n / 1080.0;
}

// The recording's surface, wherever the zoom, the layout and the 3D camera put it, through the
// same warp the compositor draws it with. A point of the surface is (0,0) at the recording's
// top-left corner and (1,1) at its bottom-right, extended past its edges. Mirror of
// ` + "`" + `quad_forward` + "`" + ` in shaders.hlsl.
fn fx_from_footage(p: vec2<f32>) -> vec2<f32> {
    let r = ctx.resolution;
    let c00 = ctx.footage_corners[0].xy * r;
    let c10 = ctx.footage_corners[0].zw * r;
    let c11 = ctx.footage_corners[1].xy * r;
    let c01 = ctx.footage_corners[1].zw * r;
    if (ctx.footage_warp > 0.5) {
        let p1 = c10 - c00;
        let p2 = c11 - c00;
        let p3 = c01 - c00;
        let d1 = p1 - p2;
        let d2 = p3 - p2;
        let d3 = p2 - p1 - p3;
        let den = d1.x * d2.y - d2.x * d1.y;
        let g = (d3.x * d2.y - d2.x * d3.y) / den;
        let h = (d1.x * d3.y - d3.x * d1.y) / den;
        return (c00 + (p1 * (1.0 + g) * p.x + p3 * (1.0 + h) * p.y) / (g * p.x + h * p.y + 1.0)) / r;
    }
    return (c00 + p.x * (c10 - c00) + p.y * (c01 - c00) + p.x * p.y * (c00 - c10 - c01 + c11)) / r;
}

fn fx_footage_root(t: f32, e: vec2<f32>, f: vec2<f32>, g: vec2<f32>, h: vec2<f32>) -> vec3<f32> {
    let dx = e.x + g.x * t;
    let dy = e.y + g.y * t;
    var s = (h.y - f.y * t) / dy;
    if (abs(dx) > abs(dy)) {
        s = (h.x - f.x * t) / dx;
    }
    let inside = s >= -0.02 && s <= 1.02 && t >= -0.02 && t <= 1.02;
    return vec3<f32>(s, t, select(0.0, 1.0, inside));
}

// The point of the recording's surface under ` + "`" + `uv` + "`" + `: fx_from_footage backwards. Where no point of
// the surface lands (past its horizon), a point far outside 0..1. Mirror of ` + "`" + `quad_inverse` + "`" + ` in
// shaders.hlsl.
fn fx_to_footage(uv: vec2<f32>) -> vec2<f32> {
    let none = vec2<f32>(-1.0e4);
    let r = ctx.resolution;
    let c00 = ctx.footage_corners[0].xy * r;
    let c10 = ctx.footage_corners[0].zw * r;
    let c11 = ctx.footage_corners[1].xy * r;
    let c01 = ctx.footage_corners[1].zw * r;
    if (ctx.footage_warp > 0.5) {
        let p1 = c10 - c00;
        let p2 = c11 - c00;
        let p3 = c01 - c00;
        let d1 = p1 - p2;
        let d2 = p3 - p2;
        let d3 = p2 - p1 - p3;
        let den = d1.x * d2.y - d2.x * d1.y;
        let g = (d3.x * d2.y - d2.x * d3.y) / den;
        let h = (d1.x * d3.y - d3.x * d1.y) / den;
        let q = uv * r - c00;
        let m00 = p1.x * (1.0 + g) - g * q.x;
        let m01 = p3.x * (1.0 + h) - h * q.x;
        let m10 = p1.y * (1.0 + g) - g * q.y;
        let m11 = p3.y * (1.0 + h) - h * q.y;
        let det = m00 * m11 - m01 * m10;
        let st = vec2<f32>(q.x * m11 - m01 * q.y, m00 * q.y - q.x * m10) / det;
        // Behind the camera: the homography reaches the point, the picture never shows it.
        if (g * st.x + h * st.y + 1.0 <= 0.0) {
            return none;
        }
        return st;
    }
    let e = c10 - c00;
    let f = c01 - c00;
    let g = c00 - c10 - c01 + c11;
    let h = uv * r - c00;
    let k2 = g.x * f.y - g.y * f.x;
    let k1 = e.x * f.y - e.y * f.x + h.x * g.y - h.y * g.x;
    let k0 = h.x * e.y - h.y * e.x;
    if (abs(k2) < 1e-5 * abs(k1)) {
        if (abs(k1) < 1e-6) {
            return none;
        }
        return fx_footage_root(-k0 / k1, e, f, g, h).xy;
    }
    let disc = k1 * k1 - 4.0 * k2 * k0;
    if (disc < 0.0) {
        return none;
    }
    let q = -0.5 * (k1 + select(-1.0, 1.0, k1 >= 0.0) * sqrt(disc));
    let r0 = fx_footage_root(q / k2, e, f, g, h);
    let r1 = fx_footage_root(select(q / k2, k0 / q, abs(q) > 0.0), e, f, g, h);
    return select(r1.xy, r0.xy, r0.z > 0.5);
}

fn fx_pcg(v: u32) -> u32 {
    let state = v * 747796405u + 2891336453u;
    let word = ((state >> ((state >> 28u) + 4u)) ^ state) * 277803737u;
    return (word >> 22u) ^ word;
}

fn fx_hash(p: vec2<u32>) -> f32 {
    return f32(fx_pcg(p.x ^ fx_pcg(p.y)) >> 8u) / 16777216.0;
}

struct FxVsOut {
    @builtin(position) pos: vec4<f32>,
    @location(0) uv: vec2<f32>,
};

@vertex
fn fx_vs(@builtin(vertex_index) i: u32) -> FxVsOut {
    let p = vec2<f32>(f32((i << 1u) & 2u), f32(i & 2u));
    var o: FxVsOut;
    o.pos = vec4<f32>(p.x * 2.0 - 1.0, 1.0 - p.y * 2.0, 0.0, 1.0);
    o.uv = p;
    return o;
}

@fragment
fn fx_fs(v: FxVsOut) -> @location(0) vec4<f32> {
    return effect(v.uv);
}
`

const PreludeImage = `
@group(0) @binding(5) var fx_image: texture_2d<f32>;

// The effect's own image, straight alpha: (0,0) its top-left corner, (1,1) its bottom-right.
// Transparent outside 0..1.
fn image(uv: vec2<f32>) -> vec4<f32> {
    let inside = all(uv >= vec2<f32>(0.0)) && all(uv <= vec2<f32>(1.0));
    let c = select(vec4<f32>(0.0), textureSampleLevel(fx_image, fx_sampler, uv, 0.0), inside);
    return vec4<f32>(c.rgb / max(c.a, 0.0001), c.a);
}
`
