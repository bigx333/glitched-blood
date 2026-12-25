// Tables of View.role for VoiceOver (Glitched Nova addition, see pkg/UPSTREAM.md and ui/access_role.blood), told
// as MyGo tells them. Included by a11y_mac.m in UiA11yElement's implementation.

static bool as_cell(uint32_t bits) { return UI_A11Y_AS(bits) == AS_CELL || UI_A11Y_AS(bits) == AS_COLUMN_HEADER; }

// The parent, if it is `role`.
- (UiA11yElement *)within:(uint32_t)role {
    id p = self.accessibilityParent;
    return [p isKindOfClass:UiA11yElement.class] && UI_A11Y_AS(((UiA11yElement *)p).asBits) == role ? p : nil;
}

- (NSArray<UiA11yElement *> *)tableRows {
    NSMutableArray *rows = [NSMutableArray array];
    if (UI_A11Y_AS(self.asBits) == AS_TABLE) for (UiA11yElement *c in self.childList) if (UI_A11Y_AS(c.asBits) == AS_ROW) [rows addObject:c];
    return rows;
}

- (NSArray<UiA11yElement *> *)rowCells {
    NSMutableArray *cells = [NSMutableArray array];
    if (UI_A11Y_AS(self.asBits) == AS_ROW) for (UiA11yElement *c in self.childList) if (as_cell(c.asBits)) [cells addObject:c];
    return cells;
}

// The headers of a table, in the first row that has any.
- (NSArray<UiA11yElement *> *)tableHeaders {
    for (UiA11yElement *row in self.tableRows) {
        NSMutableArray *found = [NSMutableArray array];
        for (UiA11yElement *c in row.rowCells) if (UI_A11Y_AS(c.asBits) == AS_COLUMN_HEADER) [found addObject:c];
        if (found.count) return found;
    }
    return @[];
}

- (NSArray *)accessibilityRows { return UI_A11Y_AS(self.asBits) == AS_TABLE ? self.tableRows : [super accessibilityRows]; }
- (NSArray *)accessibilityVisibleRows { return UI_A11Y_AS(self.asBits) == AS_TABLE ? self.tableRows : [super accessibilityVisibleRows]; }

- (NSInteger)accessibilityColumnCount {
    NSUInteger most = 0;
    for (UiA11yElement *row in self.tableRows) most = MAX(most, row.rowCells.count);
    return (NSInteger)most;
}

- (NSRange)accessibilityRowIndexRange {
    UiA11yElement *row = as_cell(self.asBits) ? [self within:AS_ROW] : nil, *table = [row within:AS_TABLE];
    NSUInteger at = table ? [table.tableRows indexOfObjectIdenticalTo:row] : NSNotFound;
    return at == NSNotFound ? NSMakeRange(NSNotFound, 0) : NSMakeRange(at, 1);
}

- (NSRange)accessibilityColumnIndexRange {
    UiA11yElement *row = as_cell(self.asBits) ? [self within:AS_ROW] : nil;
    NSUInteger at = row ? [row.rowCells indexOfObjectIdenticalTo:self] : NSNotFound;
    return at == NSNotFound ? NSMakeRange(NSNotFound, 0) : NSMakeRange(at, 1);
}

- (NSArray *)accessibilityColumnHeaderUIElements {
    if (UI_A11Y_AS(self.asBits) == AS_TABLE) return self.tableHeaders;
    if (UI_A11Y_AS(self.asBits) != AS_CELL) return nil;
    NSArray<UiA11yElement *> *headers = [[self within:AS_ROW] within:AS_TABLE].tableHeaders;
    NSRange at = self.accessibilityColumnIndexRange;
    return at.location < headers.count ? @[ headers[at.location] ] : nil;
}

- (NSAccessibilitySortDirection)accessibilitySortDirection {
    if (UI_A11Y_AS(self.asBits) != AS_COLUMN_HEADER) return NSAccessibilitySortDirectionUnknown;
    uint32_t order = UI_A11Y_AS_LEVEL(self.asBits);
    return order == 1u ? NSAccessibilitySortDirectionAscending : order == 2u ? NSAccessibilitySortDirectionDescending : NSAccessibilitySortDirectionUnknown;
}

// AppKit asks elements in two ways, and leaves these out of the newer one for a cell and a table, as MyGo found:
// so they're told in the older way too.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
#pragma clang diagnostic ignored "-Wdeprecated-implementations"
- (NSArray<NSAccessibilityAttributeName> *)accessibilityAttributeNames {
    NSArray *names = [super accessibilityAttributeNames] ?: @[];
    switch (UI_A11Y_AS(self.asBits)) {
    case AS_CELL:          return [names arrayByAddingObjectsFromArray:@[ @"AXRowIndexRange", @"AXColumnIndexRange", @"AXColumnHeaderUIElements" ]];
    case AS_COLUMN_HEADER: return [names arrayByAddingObjectsFromArray:@[ @"AXRowIndexRange", @"AXColumnIndexRange", @"AXSortDirection" ]];
    case AS_TABLE:         return [names arrayByAddingObject:@"AXColumnHeaderUIElements"];
    default:               return names;
    }
}

- (id)accessibilityAttributeValue:(NSAccessibilityAttributeName)name {
    if (as_cell(self.asBits) || UI_A11Y_AS(self.asBits) == AS_TABLE) {
        bool row = [name isEqualToString:@"AXRowIndexRange"];
        if (row || [name isEqualToString:@"AXColumnIndexRange"]) {
            NSRange at = row ? self.accessibilityRowIndexRange : self.accessibilityColumnIndexRange;
            return at.location == NSNotFound ? nil : [NSValue valueWithRange:at];
        }
        if ([name isEqualToString:@"AXColumnHeaderUIElements"]) return self.accessibilityColumnHeaderUIElements;
        if ([name isEqualToString:@"AXSortDirection"]) {
            NSAccessibilitySortDirection d = self.accessibilitySortDirection;
            return d == NSAccessibilitySortDirectionAscending ? @"AXAscendingSortDirection" : d == NSAccessibilitySortDirectionDescending ? @"AXDescendingSortDirection" : @"AXUnknownSortDirection";
        }
    }
    return [super accessibilityAttributeValue:name];
}
#pragma clang diagnostic pop
