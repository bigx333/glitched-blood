
#line 1 "shader_entry"
struct BloodShaderV {
    float4 pos [[position]];
    float4 rect [[flat]];
    uint iid [[flat]];
#ifdef SHADER_MAKES
    float4 a [[flat]];
    float4 b [[flat]];
#endif
};

vertex BloodShaderV blood_shader_vs(uint vid [[vertex_id]], uint iid [[instance_id]],
#ifdef SHADER_MAKES
    constant Uniforms &u [[buffer(5)]],
#endif
    constant BloodShaderDraw &d [[buffer(6)]], device const float *data [[buffer(7)]]) {
    const float2 corners[6] = { float2(0, 0), float2(1, 0), float2(0, 1), float2(1, 0), float2(1, 1), float2(0, 1) };
    BloodShaderV out;
    out.rect = d.rect;
#ifdef SHADER_MAKES
    ShaderMade made = make(iid, d.time, u);
    out.rect = float4(d.rect.xy + made.rect.xy, made.rect.zw);
    out.a = made.a;
    out.b = made.b;
#else
    if (d.instances > 0u) {
        device const float *r = data + iid * (4u + d.stride);
        out.rect = float4(d.rect.xy + float2(r[0], r[1]), r[2], r[3]);
    }
#endif
    float2 pt = out.rect.xy + corners[vid] * out.rect.zw;
    // A text mask may reach past the text's box, so the box itself does not bound the ink.
    if (d.flags & 2u) pt = (d.mask.xy + corners[vid] * d.mask.zw) / d.scale;
    float2 vp = max(d.viewport, float2(1.0f));
    out.pos = float4(pt.x / vp.x * 2.0f - 1.0f, 1.0f - pt.y / vp.y * 2.0f, 0.0f, 1.0f);
    out.iid = iid;
    return out;
}

static inline float blood_clip(constant BloodShaderDraw &d, float2 pt) {
    if (!any(d.clip != 0.0f)) return 1.0f;
    float2 lo = d.clip.xy, hi = d.clip.xy + d.clip.zw;
    if (!(pt.x >= lo.x && pt.y >= lo.y && pt.x < hi.x && pt.y < hi.y)) return 0.0f;
    float2 mid = (lo + hi) * 0.5f;
    float r = pt.y < mid.y ? (pt.x < mid.x ? d.clip_radii.x : d.clip_radii.y) : (pt.x < mid.x ? d.clip_radii.w : d.clip_radii.z);
    if (!(r > 0.01f)) return 1.0f;
    float2 q = abs(pt - mid) - (hi - lo) * 0.5f + r;
    if (!(q.x > 0.0f && q.y > 0.0f)) return 1.0f;
    return clamp(0.5f - (length(q) - r) * d.scale, 0.0f, 1.0f);
}

static inline float3 blood_to_srgb(float3 c) {
    c = clamp(c, 0.0f, 1.0f);
    return select(1.055f * pow(c, 1.0f / 2.4f) - 0.055f, c * 12.92f, c <= 0.0031308f);
}
static inline float3 blood_to_linear(float3 c) {
    c = clamp(c, 0.0f, 1.0f);
    return select(pow((c + 0.055f) / 1.055f, 2.4f), c / 12.92f, c <= 0.04045f);
}

static inline ShaderIn blood_shader_in(BloodShaderV v, constant BloodShaderDraw &d, device const float *data,
                                       float2 pt, float4 under) {
    ShaderIn in;
    in.pos = pt - v.rect.xy;
    in.size = v.rect.zw;
    in.pixel = v.pos.xy;
    in.under = under;
    in.scale = d.scale;
    in.time = d.time;
    in.instance = v.iid;
#ifdef SHADER_MAKES
    in.count = 0u;
    in.a = v.a;
    in.b = v.b;
#else
    in.count = d.instances > 0u ? d.stride : 0u;
    in.a = in.b = float4(0.0f);
#endif
    in.data = data + v.iid * (4u + d.stride) + 4u;
    return in;
}

static inline float4 blood_shader_color(BloodShaderV v, float4 under, float2 target_px, constant Uniforms &u,
    constant BloodShaderDraw &d, device const float *data, array<texture2d<float>, 4> tex, texture2d<float> mask) {
    float2 pt = v.pos.xy * d.viewport / max(target_px, float2(1.0f));
    float cover = blood_clip(d, pt) * d.alpha;
    if (d.flags & 2u) {
        float2 p = floor(v.pos.xy - d.mask.xy);
        cover *= all(p >= 0.0f) && all(p < d.mask.zw) ? mask.read(uint2(p)).r : 0.0f;
    }
    if (cover <= 0.0005f) discard_fragment();
    float4 c = shade(blood_shader_in(v, d, data, pt, under), u, ShaderImages { tex, d.images }) * cover;
    c.a = clamp(c.a, 0.0f, 1.0f);
#if BLOOD_BLEND_SRGB
    c = clamp(c + under * (1.0f - c.a), 0.0f, 1.0f);
#endif
    return c;
}

// For a target that holds linear light behind an sRGB format, the usual one.
fragment float4 blood_shader_fs(BloodShaderV v [[stage_in]],
#if BLOOD_BLEND_SRGB
    float4 dst [[color(0)]],
#endif
    constant float2 &target_px [[buffer(4)]],
    constant Uniforms &u [[buffer(5)]], constant BloodShaderDraw &d [[buffer(6)]],
    device const float *data [[buffer(7)]], array<texture2d<float>, 4> tex [[texture(0)]],
    texture2d<float> mask [[texture(4)]]) {
#if BLOOD_BLEND_SRGB
    float4 under = float4(dst.a > 0.0f ? blood_to_srgb(dst.rgb / dst.a) * dst.a : float3(0.0f), dst.a);
#else
    float4 under = float4(0.0f);
#endif
    float4 c = blood_shader_color(v, under, target_px, u, d, data, tex, mask);
    return c.a > 0.0f ? float4(blood_to_linear(c.rgb / c.a) * c.a, c.a) : float4(0.0f);
}

// For a target that holds sRGB values (RenderOptions.srgb_blend).
fragment float4 blood_shader_encoded_fs(BloodShaderV v [[stage_in]],
#if BLOOD_BLEND_SRGB
    float4 under [[color(0)]],
#endif
    constant float2 &target_px [[buffer(4)]],
    constant Uniforms &u [[buffer(5)]], constant BloodShaderDraw &d [[buffer(6)]],
    device const float *data [[buffer(7)]], array<texture2d<float>, 4> tex [[texture(0)]],
    texture2d<float> mask [[texture(4)]]) {
#if !BLOOD_BLEND_SRGB
    float4 under = float4(0.0f);
#endif
    return blood_shader_color(v, under, target_px, u, d, data, tex, mask);
}

// A pass keeps the numbers the shader returns: no blending and no color conversion.
fragment float4 blood_shader_pass_fs(BloodShaderV v [[stage_in]],
    constant Uniforms &u [[buffer(5)]], constant BloodShaderDraw &d [[buffer(6)]],
    device const float *data [[buffer(7)]], array<texture2d<float>, 4> tex [[texture(0)]]) {
    return shade(blood_shader_in(v, d, data, v.pos.xy, float4(0.0f)), u, ShaderImages { tex, d.images });
}
