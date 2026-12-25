// How deep a call goes into the stack: `nova_gallery_depth_mark` fills what is free below with a pattern, and
// `nova_gallery_depth_seen` tells how much of it is gone.
#include <pthread.h>
#include <stdint.h>

enum { MOST = 6 << 20, CLEAR = 1024 };
static const uint64_t PATTERN = 0x5AFE57AC5AFE57ACull;
static _Thread_local uint64_t *low, *high;

// The lowest address of this thread's stack, past its guard; 0 when the system doesn't say.
static uintptr_t floor_of_stack(void) {
#ifdef __APPLE__
    pthread_t me = pthread_self();
    return (uintptr_t)pthread_get_stackaddr_np(me) - pthread_get_stacksize_np(me) + (64 << 10);
#else
    return 0;
#endif
}

__attribute__((noinline)) void nova_gallery_depth_mark(void) {
    uintptr_t here = (uintptr_t)__builtin_frame_address(0) - CLEAR, least = floor_of_stack();
    low = high = 0;
    if (!least || here < least + MOST / 64) return;
    if (here - least > MOST) least = here - MOST;
    low = (uint64_t *)((least + 7) & ~(uintptr_t)7), high = (uint64_t *)(here & ~(uintptr_t)7);
    // From the top: a stack may have to be touched page by page.
    for (volatile uint64_t *p = high; p-- > low;) *p = PATTERN;
}

__attribute__((noinline)) uint64_t nova_gallery_depth_seen(void) {
    const volatile uint64_t *p = low;
    while (p < high && *p == PATTERN) p++;
    return (uint64_t)((uintptr_t)high - (uintptr_t)p);
}
