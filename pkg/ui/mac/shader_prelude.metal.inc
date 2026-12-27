// What every app shader sees (mac/shader_mac.inc puts this before the app's source and the entry
// points after it). Colors are premultiplied sRGB, as in CSS and Kage, not linear. An app defines:
//
//   struct Uniforms { ... };
//   float4 shade(ShaderIn in, constant Uniforms &u, ShaderImages images)
#include <metal_stdlib>
using namespace metal;

struct BloodShaderDraw {
    float4 rect;
    float4 clip;
    float4 clip_radii;
    float4 mask;
    float2 viewport;
    float scale;
    float time;
    float alpha;
    uint flags;
    uint stride;
    uint instances;
    uint images;
    uint pad[3];
};

struct ShaderIn {
    float2 pos;     // Points from the top left of the rect the shader fills.
    float2 size;    // That rect's size, in points.
    float2 pixel;   // The pixel's center in the window, or in the pass's texture.
    float4 under;   // What is drawn below, or zero where the GPU can't tell and in passes.
    float scale;    // Pixels per point.
    float time;     // Seconds.
    uint instance;  // Which of ShaderDraw.instances, else 0.
    uint count;
    float4 a, b;    // What `make` gave the quad.
    device const float *data;
    // Float `i` of the instance's own, 0 past its last.
    float at(uint i) const { return i < count ? data[i] : 0.0f; }
};

// A quad that the shader's own `make` places: its rect in the node's points, and numbers for `shade`.
struct ShaderMade { float4 rect; float4 a; float4 b; };

struct ShaderImages {
    array<texture2d<float>, 4> tex;
    uint straight;
};

static inline float2 image_size(ShaderImages m, uint i) {
    return float2(m.tex[i].get_width(), m.tex[i].get_height());
}

// The pixel at `p`, in the image's pixels from its top left; transparent outside.
static inline float4 image_at(ShaderImages m, uint i, float2 p) {
    float2 q = floor(p);
    float2 size = image_size(m, i);
    if (!(q.x >= 0.0f && q.y >= 0.0f && q.x < size.x && q.y < size.y)) return float4(0.0f);
    float4 c = m.tex[i].read(uint2(q));
    return (m.straight >> i) & 1u ? float4(c.rgb * c.a, c.a) : c;
}

// Blended between the pixels around `p` and clamped to the image's edges, as a texture is filtered.
static inline float4 image_sample(ShaderImages m, uint i, float2 p) {
    float2 hi = image_size(m, i) - 1.0f;
    float2 q = p - 0.5f;
    float2 f = floor(q);
    float2 w = q - f;
    float4 a = image_at(m, i, clamp(f, 0.0f, hi));
    float4 b = image_at(m, i, clamp(f + float2(1, 0), 0.0f, hi));
    float4 c = image_at(m, i, clamp(f + float2(0, 1), 0.0f, hi));
    float4 d = image_at(m, i, clamp(f + float2(1, 1), 0.0f, hi));
    return mix(mix(a, b, w.x), mix(c, d, w.x), w.y);
}
#line 1 "shader"
