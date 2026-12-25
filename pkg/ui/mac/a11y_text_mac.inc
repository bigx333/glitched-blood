// Text fields of the app's own for VoiceOver (Glitched Nova addition, see pkg/UPSTREAM.md and
// ui/text_input.blood). Included by a11y_mac.m in UiA11yElement's implementation.
#define UI_A11Y_OWN_TEXT  1u // In UiA11yNode.reserved: pos_in_set and set_size are the selection, in bytes.
#define UI_A11Y_MULTILINE 2u
#define UI_A11Y_REPLACES  4u // Input methods read and replace it (ime_text_mac.inc).

// The place in UTF-16 of the byte `at` of the value.
- (NSUInteger)textPlace:(uint32_t)at {
    const char *utf8 = self.valueText.UTF8String;
    size_t n = utf8 ? MIN((size_t)at, strlen(utf8)) : 0u;
    while (n > 0u && ((unsigned char)utf8[n] & 0xC0u) == 0x80u) n--;
    return n ? [[NSString alloc] initWithBytes:utf8 length:n encoding:NSUTF8StringEncoding].length : 0u;
}

- (NSRange)ownSelection {
    NSUInteger from = [self textPlace:self.selFrom], to = [self textPlace:self.selTo];
    return NSMakeRange(from, to >= from ? to - from : 0u);
}

- (NSString *)accessibilityStringForRange:(NSRange)range {
    if (self.roleRaw != UI_A11Y_ROLE_TEXT_FIELD || range.location > self.valueText.length) return nil;
    return [self.valueText substringWithRange:NSMakeRange(range.location, MIN(range.length, self.valueText.length - range.location))];
}

- (NSRange)accessibilityVisibleCharacterRange {
    return NSMakeRange(0u, self.valueText.length);
}

- (NSInteger)lineAt:(NSUInteger)place {
    NSInteger line = 0;
    for (NSUInteger i = 0; i < MIN(place, self.valueText.length); i++) if ([self.valueText characterAtIndex:i] == '\n') line++;
    return line;
}

- (NSInteger)accessibilityInsertionPointLineNumber {
    return self.textBits & UI_A11Y_OWN_TEXT ? [self lineAt:[self ownSelection].location] : 0;
}

- (NSInteger)accessibilityLineForIndex:(NSInteger)index {
    return index < 0 ? 0 : [self lineAt:(NSUInteger)index];
}

// Lines are those the text has, not those it's wrapped into.
- (NSRange)accessibilityRangeForLine:(NSInteger)line {
    NSUInteger from = 0, n = self.valueText.length;
    for (NSInteger at = 0; at < line; at++) {
        while (from < n && [self.valueText characterAtIndex:from] != '\n') from++;
        if (from >= n) return NSMakeRange(NSNotFound, 0);
        from++;
    }
    NSUInteger to = from;
    while (to < n && [self.valueText characterAtIndex:to] != '\n') to++;
    return NSMakeRange(from, to - from);
}
