#pragma once

static void TestCandidateCorrectionDisplay() {
    NSString *suite = [@"msime.correction-display." stringByAppendingString:NSUUID.UUID.UUIDString];
    NSUserDefaults *defaults = [[NSUserDefaults alloc] initWithSuiteName:suite];
    MSIMEAppearancePreferences *preferences = [[MSIMEAppearancePreferences alloc] initWithDefaults:defaults];
    MSIMEInputController *controller = [MSIMEInputController alloc];
    [controller setValue:preferences forKey:@"appearance"];
    NSArray *candidates = @[
        @{@"id": @1, @"text": @"四通", @"corrected": @YES, @"annotation": @"siton"},
        @{@"id": @2, @"text": @"司通", @"corrected": @YES, @"annotation": @"AB"},
        @{@"id": @3, @"text": @"斯通", @"annotation": @"siton"}
    ];
    [controller setValue:@{@"scheme": @0, @"editing_text": @"SI'TON", @"preedit": @"SI'TON", @"candidates": candidates}
                  forKey:@"view"];
    NSFont *font = [NSFont systemFontOfSize:15];
    const auto layout = ^MSIMECandidatePageGeometry {
        return [controller candidatePageGeometry:candidates font:font glossFont:font showSelectedBar:NO inset:8 paging:NO
                                         visible:NSMakeRect(0, 0, 1200, 900) preeditWidth:0 minimumWidth:0 reservesGloss:NO];
    };
    assert([preferences.candidateCorrectionDisplay isEqual:@"full"]);
    const auto full = layout();
    assert([full.texts[0] isEqual:@"四通*"] && [full.annotations[0] isEqual:@"(siton)"]);
    assert([full.tooltips[0] isEqual:@"四通*(siton)"]);

    [preferences applySharedCandidatePreferences:@{@"candidate_correction_display": @"marker"}];
    const auto marker = layout();
    assert([marker.texts[0] isEqual:@"四通*"] && [marker.annotations[0] isEqual:@""]);
    assert([marker.tooltips[0] isEqual:@"四通*"] && marker.width < full.width);
    assert([marker.annotations[1] isEqual:@"(AB)"] && [marker.annotations[2] isEqual:@"(siton)"]);

    [preferences applySharedCandidatePreferences:@{@"candidate_correction_display": @"hidden"}];
    const auto hidden = layout();
    assert([hidden.texts[0] isEqual:@"四通"] && [hidden.annotations[0] isEqual:@""]);
    assert([hidden.tooltips[0] isEqual:@"四通"]);
    assert([hidden.texts[1] isEqual:@"司通"] && [hidden.annotations[1] isEqual:@"(AB)"]);
    assert([hidden.annotations[2] isEqual:@"(siton)"]);
    NSDictionary *original = candidates[0];
    assert([original[@"corrected"] isEqual:@YES] && [original[@"id"] isEqual:@1]);
    assert([original[@"text"] isEqual:@"四通"] && [original[@"annotation"] isEqual:@"siton"]);

    [preferences applySharedCandidatePreferences:@{}];
    assert([layout().tooltips[0] isEqual:full.tooltips[0]]);
    MSIMERemoveTestPreferenceSuite(defaults, suite);
}
