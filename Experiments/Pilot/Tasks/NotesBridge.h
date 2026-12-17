#import <Foundation/Foundation.h>

// Only accepts escaped note content. No arbitrary target, selector or script.
NSInteger PilotCreateNote(NSString * _Nonnull html, NSString * _Nullable * _Nonnull readback);
