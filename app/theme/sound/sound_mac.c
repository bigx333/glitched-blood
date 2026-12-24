// Plays one sound through an Audio Queue on the default output, as MyGo does, without waiting for
// it: each sound has a queue of its own, which frees itself once it has played. Opening the output
// can take a while, so all of it happens off the caller's thread.

#include <AudioToolbox/AudioToolbox.h>
#include <dispatch/dispatch.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

static _Atomic uint32_t playing;

static void finish(AudioQueueRef q) {
    AudioQueueDispose(q, true);
    atomic_fetch_sub(&playing, 1);
}

// The samples are all in one buffer: when it is done, let the output play what it still holds.
static void buffer_done(void *user, AudioQueueRef q, AudioQueueBufferRef b) {
    (void)user;
    (void)b;
    AudioQueueStop(q, false);
}

static void running_changed(void *user, AudioQueueRef q, AudioQueuePropertyID id) {
    (void)user;
    UInt32 running = 1, size = sizeof(running);
    if (AudioQueueGetProperty(q, id, &running, &size) != noErr || running) return;
    // A queue can't be disposed of from its own callback.
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{ finish(q); });
}

static void play(float *samples, uint32_t n, uint32_t rate) {
    AudioStreamBasicDescription f = {
        .mSampleRate = rate, .mFormatID = kAudioFormatLinearPCM, .mFormatFlags = kAudioFormatFlagIsFloat,
        .mBytesPerPacket = 4, .mFramesPerPacket = 1, .mBytesPerFrame = 4, .mChannelsPerFrame = 1, .mBitsPerChannel = 32,
    };
    AudioQueueRef q = NULL;
    AudioQueueBufferRef b = NULL;
    if (AudioQueueNewOutput(&f, buffer_done, NULL, NULL, NULL, 0, &q) != noErr) {
        free(samples);
        atomic_fetch_sub(&playing, 1);
        return;
    }
    OSStatus st = AudioQueueAllocateBuffer(q, n * 4, &b);
    if (st == noErr) {
        memcpy(b->mAudioData, samples, (size_t)n * 4);
        b->mAudioDataByteSize = n * 4;
        st = AudioQueueEnqueueBuffer(q, b, 0, NULL);
    }
    free(samples);
    if (st == noErr) st = AudioQueueAddPropertyListener(q, kAudioQueueProperty_IsRunning, running_changed, NULL);
    if (st == noErr) st = AudioQueueStart(q, NULL);
    if (st != noErr) finish(q);
}

// Plays `n` mono samples at `rate` a second, times `gain`. Returns 1, or 0 if it can't.
uint32_t nova_sound_play(const float *samples, size_t n, uint32_t rate, float gain) {
    if (!samples || n == 0 || n > UINT32_MAX / 4 || rate == 0) return 0;
    float *copy = malloc(n * sizeof(float));
    if (!copy) return 0;
    for (size_t i = 0; i < n; i++) copy[i] = samples[i] * gain;
    atomic_fetch_add(&playing, 1);
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{ play(copy, (uint32_t)n, rate); });
    return 1;
}

// How many sounds have not finished.
uint32_t nova_sound_playing(void) { return atomic_load(&playing); }
