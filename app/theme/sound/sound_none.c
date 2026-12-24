// No sound output here yet.
#include <stddef.h>
#include <stdint.h>

uint32_t nova_sound_play(const float *samples, size_t n, uint32_t rate, float gain) {
    (void)samples;
    (void)n;
    (void)rate;
    (void)gain;
    return 0;
}

uint32_t nova_sound_playing(void) { return 0; }
