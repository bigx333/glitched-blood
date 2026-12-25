// For tests in the macOS 14 VM only: the call our build makes that came with macOS 15.
#import <Metal/Metal.h>
#import <objc/runtime.h>
static void set_math(id self, SEL _cmd, NSInteger mode) { [(MTLCompileOptions *)self setFastMathEnabled:mode != 0]; }
__attribute__((constructor)) static void start(void) {
    Class c = object_getClass([[MTLCompileOptions alloc] init]);
    class_addMethod(c, sel_registerName("setMathMode:"), (IMP)set_math, "v@:q");
}
