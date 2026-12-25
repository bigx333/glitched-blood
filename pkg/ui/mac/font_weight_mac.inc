// The weight of a font given by its file (Glitched Nova addition, see pkg/UPSTREAM.md). Included by
// metal_mac.m before file_desc.
//
// CoreText ignores the weight trait for a font that isn't installed. But a variable font's file lists its
// named weights as faces, and a collection its fonts, so the one nearest to `w` of those that slant and
// spread as the first does is the font at that weight.
static CTFontDescriptorRef nearest_face(CFArrayRef all, uint8_t w) {
    CTFontDescriptorRef best = NULL;
    double best_off = 0.0, slant = 0.0, width = 0.0;
    for (CFIndex i = 0; i < CFArrayGetCount(all); i++) {
        CTFontDescriptorRef d = (CTFontDescriptorRef)CFArrayGetValueAtIndex(all, i);
        NSDictionary *traits = CFBridgingRelease(CTFontDescriptorCopyAttribute(d, kCTFontTraitsAttribute));
        const double s = [traits[(__bridge NSString *)kCTFontSlantTrait] doubleValue];
        const double wide = [traits[(__bridge NSString *)kCTFontWidthTrait] doubleValue];
        if (i == 0) { slant = s; width = wide; }
        else if (fabs(s - slant) > 0.01 || fabs(wide - width) > 0.01) continue;
        const double off = fabs([traits[(__bridge NSString *)kCTFontWeightTrait] doubleValue] - (double)weight_trait(w));
        if (!best || off < best_off - 0.001) { best = d; best_off = off; }
    }
    return best;
}
