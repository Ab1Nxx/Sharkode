#import "NotesBridge.h"
#import <ScriptingBridge/ScriptingBridge.h>

// Only the selectors used by this bridge. The application supplies their
// implementations at runtime via ScriptingBridge.
@interface PilotNotesFolder : SBObject
- (NSString *)id;
@property(readonly) BOOL shared;
- (SBElementArray *)notes;
@end
@interface PilotNotesAccount : SBObject
@property(readonly) PilotNotesFolder *defaultFolder;
@end
@interface PilotNotesApplication : SBApplication
@property(readonly) PilotNotesAccount *defaultAccount;
@end
@interface PilotNotesNote : SBObject
- (NSString *)id;
@property(readonly) NSString *plaintext;
- (id)showSeparately:(BOOL)separately;
@end

NSInteger PilotCreateNote(NSString *html, NSString **readback) {
    BOOL submitted = NO;
    @try {
        NSURL *url = [NSURL fileURLWithPath:@"/System/Applications/Notes.app"];
        PilotNotesApplication *app = [SBApplication applicationWithURL:url];
        if (!app) return 1;
        app.timeout = 60 * 60;
        PilotNotesFolder *folder = [[app.defaultAccount defaultFolder] get];
        if (!folder || ![folder id].length || folder.lastError) return 1;
        if (folder.shared || folder.lastError) return 2;
        Class cls = [app classForScriptingClass:@"note"];
        PilotNotesNote *item = [[cls alloc] initWithProperties:@{@"body":html}];
        SBElementArray *notes = folder.notes;
        if (!item || !notes) return 1;
        submitted = YES;
        [notes insertObject:item atIndex:0];
        if (![item id].length || item.lastError) return 3;
        for (NSInteger i=0; i<5; ++i) {
            NSString *value = item.plaintext;
            if (!item.lastError && value.length) { *readback = value; break; }
            [NSThread sleepForTimeInterval:0.12];
        }
        if (!*readback) return 3;
        [item showSeparately:NO];
        [app activate];
        return 0;
    } @catch (NSException *exception) {
        return submitted ? 3 : 1;
    }
}
