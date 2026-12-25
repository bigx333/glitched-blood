// What an input method reads of the focused element's own text (View.text_input), which the host has for screen
// readers, and which part of it it means to replace: for reconversion, suggestions and dictation (Glitched Nova
// addition, see pkg/UPSTREAM.md). Included by shell_mac.m before its NSTextInputClient. All of it is counted in
// UTF-16. The toolkit's own fields say no such text, and a secret one tells nothing.

// The text, with what is being composed in it, and what is selected; or nil.
static NSString *ime_own_text(MacShell *s, NSRange *selected) {
    if (!s->a11y || shell_is_secret(s)) return nil;
    return ui_mac_a11y_own_text((__bridge id)ui_mac_a11y_focused_element(s->a11y), selected);
}

// The text with the composition in it, where that starts, and how long it is. The text can be a frame older than the
// composition, which then goes where the caret is.
static NSString *ime_document(MacShell *s, const ImePreeditSnap *snap, NSRange *selected, NSRange *composed) {
    NSString *text = ime_own_text(s, selected);
    if (!text) return nil;
    *composed = NSMakeRange(NSNotFound, 0);
    if (snap->len == 0u) return text;
    NSString *mark = [[NSString alloc] initWithBytes:snap->bytes length:snap->len encoding:NSUTF8StringEncoding] ?: @"";
    NSUInteger caret = utf8_byte_offset_to_utf16(snap->bytes, snap->len, snap->sel_end);
    NSUInteger at = selected->location >= caret ? selected->location - caret : 0u;
    if (at + mark.length <= text.length && [[text substringWithRange:NSMakeRange(at, mark.length)] isEqualToString:mark]) {
        *composed = NSMakeRange(at, mark.length);
        return text;
    }
    *composed = NSMakeRange(selected->location, mark.length);
    return [text stringByReplacingCharactersInRange:*selected withString:mark];
}

// The event that has the app select what the input method means to replace. None for the selection or the composition,
// which what comes replaces anyway, nor for a range that doesn't fit the text.
static bool ime_range_event(MacShell *s, NSRange range, HostEvent *ev) {
    if (range.location == NSNotFound) return false;
    ImePreeditSnap snap;
    snapshot_ime_preedit(s, &snap);
    NSRange selected;
    NSString *text = snap.len == 0u ? ime_own_text(s, &selected) : nil;
    if (!text || NSEqualRanges(range, selected) || range.location > text.length || range.length > text.length - range.location) return false;
    NSUInteger from = [[text substringToIndex:range.location] lengthOfBytesUsingEncoding:NSUTF8StringEncoding];
    NSUInteger to = from + [[text substringWithRange:range] lengthOfBytesUsingEncoding:NSUTF8StringEncoding];
    if (to > INT32_MAX) return false;
    *ev = (HostEvent){ .kind = UI_EV_SELECT_TEXT, .a = (int32_t)from, .b = (int32_t)to, .t_ns = shell_now_ns(s) };
    return true;
}
