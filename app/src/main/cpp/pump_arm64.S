#include "pump.h"

#if defined(__aarch64__)
    .text
    .p2align 2
    .global zr_pump
    .hidden zr_pump
    .type zr_pump, %function
zr_pump:
    .cfi_startproc
    hint    #34                     // BTI c on supporting CPUs
    stp     x29, x30, [sp, #-64]!
    .cfi_def_cfa_offset 64
    .cfi_offset 29, -64
    .cfi_offset 30, -56
    mov     x29, sp
    stp     x19, x20, [sp, #16]
    .cfi_offset 19, -48
    .cfi_offset 20, -40
    stp     x21, x22, [sp, #32]
    .cfi_offset 21, -32
    .cfi_offset 22, -24
    stp     x23, x24, [sp, #48]
    .cfi_offset 23, -16
    .cfi_offset 24, -8
    mov     w19, w0                 // source socket
    mov     w20, w1                 // destination socket
    mov     w21, w2                 // pipe reader
    mov     w22, w3                 // pipe writer

.Lfill:
    mov     w0, w19
    mov     x1, xzr
    mov     w2, w22
    mov     x3, xzr
    mov     x4, #ZR_BATCH
    mov     w5, wzr
    bl      splice
    cmp     x0, #0
    b.eq    .Lreturn
    b.lt    .Lfill_error
    mov     x23, x0                 // total bytes consumed from source
    mov     x24, x0                 // bytes still in pipe

.Ldrain:
    mov     w0, w21
    mov     x1, xzr
    mov     w2, w20
    mov     x3, xzr
    mov     x4, x24
    mov     w5, wzr
    bl      splice
    cmp     x0, #0
    b.lt    .Ldrain_error
    b.eq    .Lfallback
    subs    x24, x24, x0
    b.ne    .Ldrain
    mov     w0, w23
    b       .Lreturn

.Lfill_error:
    bl      zr_splice_error
    cmp     w0, #ZR_INTERRUPTED
    b.eq    .Lfill
    b       .Lreturn
.Ldrain_error:
    bl      zr_splice_error
    cmp     w0, #ZR_INTERRUPTED
    b.eq    .Ldrain
    cmn     w0, #2                  // terminal error
    b.eq    .Lreturn
.Lfallback:
    mov     w0, w21
    mov     w1, w20
    mov     w2, w24
    mov     w3, w23
    bl      zr_finish_batch

.Lreturn:
    ldp     x23, x24, [sp, #48]
    .cfi_restore 23
    .cfi_restore 24
    ldp     x21, x22, [sp, #32]
    .cfi_restore 21
    .cfi_restore 22
    ldp     x19, x20, [sp, #16]
    .cfi_restore 19
    .cfi_restore 20
    ldp     x29, x30, [sp], #64
    .cfi_def_cfa_offset 0
    .cfi_restore 29
    .cfi_restore 30
    ret
    .cfi_endproc
    .size zr_pump, .-zr_pump
#endif

    .section .note.GNU-stack,"",%progbits
