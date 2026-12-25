// The roles of View.role for VoiceOver (Glitched Nova addition, see pkg/UPSTREAM.md and
// ui/access_role.blood). Included by a11y_mac.m before UiA11yElement.
#define UI_A11Y_AS(bits)       (((bits) >> 8) & 31u) // In UiA11yNode.reserved, but for text fields.
#define UI_A11Y_AS_LEVEL(bits) (((bits) >> 13) & 7u)

enum { AS_NONE, AS_SPLITTER, AS_LINK, AS_HEADING, AS_TAB, AS_TAB_LIST, AS_IMAGE, AS_MENU, AS_MENU_ITEM, AS_CHECK_BOX, AS_RADIO, AS_SLIDER,
       AS_PROGRESS, AS_LIST, AS_LIST_ITEM, AS_SEPARATOR, AS_POP_UP_BUTTON, AS_GROUP, AS_TEXT, AS_TABLE, AS_ROW, AS_CELL, AS_COLUMN_HEADER,
       AS_TREE, AS_TREE_ITEM, AS_BUTTON, AS_SWITCH, AS_METER, AS_COLOR_WELL };

static NSAccessibilityRole as_role(uint32_t bits) {
    switch (UI_A11Y_AS(bits)) {
    case AS_SPLITTER: case AS_SEPARATOR: return NSAccessibilitySplitterRole;
    case AS_LINK:          return NSAccessibilityLinkRole;
    case AS_HEADING:       return @"AXHeading"; // As WebKit's: its value is its level.
    case AS_TAB: case AS_RADIO: return NSAccessibilityRadioButtonRole;
    case AS_TAB_LIST:      return NSAccessibilityTabGroupRole;
    case AS_IMAGE:         return NSAccessibilityImageRole;
    case AS_MENU:          return NSAccessibilityMenuRole;
    case AS_MENU_ITEM:     return NSAccessibilityMenuItemRole;
    case AS_CHECK_BOX:     return NSAccessibilityCheckBoxRole;
    case AS_SLIDER:        return NSAccessibilitySliderRole;
    case AS_PROGRESS:      return NSAccessibilityProgressIndicatorRole;
    case AS_LIST:          return NSAccessibilityListRole;
    case AS_POP_UP_BUTTON: return NSAccessibilityPopUpButtonRole;
    case AS_LIST_ITEM: case AS_GROUP: return NSAccessibilityGroupRole;
    case AS_TEXT:          return NSAccessibilityStaticTextRole;
    case AS_TABLE:         return NSAccessibilityTableRole;
    case AS_ROW:           return NSAccessibilityRowRole;
    case AS_CELL: case AS_COLUMN_HEADER: return NSAccessibilityCellRole;
    case AS_TREE:          return NSAccessibilityOutlineRole;
    case AS_TREE_ITEM:     return NSAccessibilityRowRole;
    case AS_BUTTON:        return NSAccessibilityButtonRole;
    case AS_SWITCH:        return NSAccessibilityCheckBoxRole;
    case AS_METER:         return NSAccessibilityLevelIndicatorRole;
    case AS_COLOR_WELL:    return NSAccessibilityColorWellRole;
    default: return nil;
    }
}

static NSAccessibilitySubrole as_subrole(uint32_t bits) {
    if (UI_A11Y_AS(bits) == AS_ROW) return NSAccessibilityTableRowSubrole;
    if (UI_A11Y_AS(bits) == AS_TREE_ITEM) return NSAccessibilityOutlineRowSubrole;
    if (UI_A11Y_AS(bits) == AS_SWITCH) return NSAccessibilitySwitchSubrole;
    return UI_A11Y_AS(bits) == AS_TAB ? NSAccessibilityTabButtonSubrole : nil;
}

// What VoiceOver says for those whose role alone doesn't say it.
static NSString *as_description(uint32_t bits) {
    switch (UI_A11Y_AS(bits)) {
    case AS_TAB:       return @"tab";
    case AS_LIST_ITEM: return @"list item";
    case AS_COLUMN_HEADER: return @"column header";
    default:           return NSAccessibilityRoleDescription(as_role(bits), as_subrole(bits));
    }
}

// The value of those that have one of their own kind; NO leaves it to the text.
static BOOL as_value(uint32_t bits, uint32_t flags, id *value) {
    switch (UI_A11Y_AS(bits)) {
    case AS_HEADING:   *value = @(UI_A11Y_AS_LEVEL(bits)); return YES;
    case AS_CHECK_BOX: case AS_SWITCH: *value = (flags & UI_A11Y_FLAG_CHECKED) ? @1 : @0; return YES;
    case AS_TAB: case AS_RADIO: *value = (flags & (UI_A11Y_FLAG_SELECTED | UI_A11Y_FLAG_CHECKED)) ? @1 : @0; return YES;
    default: return NO;
    }
}

// Which way a splitter lies: a line between panes side by side stands upright.
static NSAccessibilityOrientation as_orientation(uint32_t bits) {
    uint32_t as = UI_A11Y_AS(bits), along = UI_A11Y_AS_LEVEL(bits);
    if (as == AS_SPLITTER && along == 1u) return NSAccessibilityOrientationVertical;
    if ((as == AS_SPLITTER && along == 2u) || as == AS_SLIDER || as == AS_SEPARATOR) return NSAccessibilityOrientationHorizontal;
    return NSAccessibilityOrientationUnknown;
}

// VoiceOver's increment and decrement: the arrow key that does the same.
static bool as_steps(uint32_t bits) { return UI_A11Y_AS(bits) == AS_SPLITTER || UI_A11Y_AS(bits) == AS_SLIDER; }
static uint32_t as_step_action(uint32_t bits, bool up) {
    bool column = UI_A11Y_AS(bits) == AS_SPLITTER && UI_A11Y_AS_LEVEL(bits) == 2u;
    return column ? (up ? 0xF701u : 0xF700u) : (up ? 0xF703u : 0xF702u);
}
