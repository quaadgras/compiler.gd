// The engine's entry to and exit from a thasm stream, for arm64 (macOS).
// x25 = position in the stream, x24 = the thread's state (struct ctx),
// x16 = the gadget, x17 = its operand. Every other register is the
// program's, and so is sp.
#define G16     0
#define VPC     40
#define GSP     48
#define HOSTSP  56
#define X(n)    (64 + 8*(n))

#ifdef __APPLE__
#define SYM(x) _##x
#define PAGE(x) _##x@PAGE
#define PAGEOFF(x) _##x@PAGEOFF
#else
#define SYM(x) x
#define PAGE(x) x
#define PAGEOFF(x) :lo12:x
#endif

.text
.p2align 2
.globl SYM(thimble_enter)            // void thimble_enter(struct ctx *): does not return
SYM(thimble_enter):
    mov x24, x0
    mov x16, sp
    str x16, [x24, #HOSTSP]
    ldr x16, [x24, #GSP]
    mov sp, x16
    ldr x25, [x24, #VPC]
    ldp x0, x1, [x24, #X(0)]
    ldp x2, x3, [x24, #X(2)]
    ldp x4, x5, [x24, #X(4)]
    ldp x6, x7, [x24, #X(6)]
    ldp x8, x9, [x24, #X(8)]
    ldp x10, x11, [x24, #X(10)]
    ldp x12, x13, [x24, #X(12)]
    ldp x14, x15, [x24, #X(14)]
    ldp x19, x20, [x24, #X(19)]
    ldp x21, x22, [x24, #X(21)]
    ldr x23, [x24, #X(23)]
    ldp x26, x27, [x24, #X(26)]
    ldp x28, x29, [x24, #X(28)]
    ldr x30, [x24, #X(30)]
    ldp x16, x17, [x25], #16
    br  x16

// A system call of the program: its registers are saved in the state, the
// call is made on the thread's own stack, and x0 is its result.
.globl SYM(thimble_svc)
SYM(thimble_svc):
    stp x0, x1, [x24, #X(0)]
    stp x2, x3, [x24, #X(2)]
    stp x4, x5, [x24, #X(4)]
    stp x6, x7, [x24, #X(6)]
    stp x8, x9, [x24, #X(8)]
    stp x10, x11, [x24, #X(10)]
    stp x12, x13, [x24, #X(12)]
    stp x14, x15, [x24, #X(14)]
    stp x19, x20, [x24, #X(19)]
    stp x21, x22, [x24, #X(21)]
    str x23, [x24, #X(23)]
    stp x26, x27, [x24, #X(26)]
    stp x28, x29, [x24, #X(28)]
    str x30, [x24, #X(30)]
    str x25, [x24, #VPC]
    mov x16, sp
    str x16, [x24, #GSP]
    ldr x16, [x24, #HOSTSP]
    mov sp, x16
    mov x0, x24
    bl  SYM(thimble_syscall)
    ldr x16, [x24, #GSP]
    mov sp, x16
    ldp x0, x1, [x24, #X(0)]
    ldp x2, x3, [x24, #X(2)]
    ldp x4, x5, [x24, #X(4)]
    ldp x6, x7, [x24, #X(6)]
    ldp x8, x9, [x24, #X(8)]
    ldp x10, x11, [x24, #X(10)]
    ldp x12, x13, [x24, #X(12)]
    ldp x14, x15, [x24, #X(14)]
    ldr x30, [x24, #X(30)]
    ldp x16, x17, [x25], #16
    br  x16

// Where a thread goes on with the stream, from a signal of the host's
// (see deliver of thimble.c).
.globl SYM(thimble_dispatch)
SYM(thimble_dispatch):
    ldp x16, x17, [x25], #16
    br  x16

// The end of a signal of the program's (a function of the host's, called
// by the program with the signal's record in x0, which does not return):
// the thread goes on with the registers of the record.
#define INSIGNAL 584
#define INCALL 596
.globl SYM(thimble_sigreturn)
SYM(thimble_sigreturn):
    str xzr, [x24, #INSIGNAL]
    ldr x16, [x0, #280]             // the flags
    msr nzcv, x16
    add x16, x0, #288
    ldp q0, q1, [x16, #0]
    ldp q2, q3, [x16, #32]
    ldp q4, q5, [x16, #64]
    ldp q6, q7, [x16, #96]
    ldp q8, q9, [x16, #128]
    ldp q10, q11, [x16, #160]
    ldp q12, q13, [x16, #192]
    ldp q14, q15, [x16, #224]
    ldp q16, q17, [x16, #256]
    ldp q18, q19, [x16, #288]
    ldp q20, q21, [x16, #320]
    ldp q22, q23, [x16, #352]
    ldp q24, q25, [x16, #384]
    ldp q26, q27, [x16, #416]
    ldp q28, q29, [x16, #448]
    ldp q30, q31, [x16, #480]
    ldp x16, x17, [x0, #128]        // the program's x16 and x17
    stp x16, x17, [x24, #G16]
    ldp x16, x17, [x0, #192]        // and its x24 and x25
    stp x16, x17, [x24, #G16 + 16]
    ldr x16, [x0, #248]
    mov sp, x16
    ldr x16, [x0, #256]
    lsl x25, x16, #2
    ldp x2, x3, [x0, #16]
    ldp x4, x5, [x0, #32]
    ldp x6, x7, [x0, #48]
    ldp x8, x9, [x0, #64]
    ldp x10, x11, [x0, #80]
    ldp x12, x13, [x0, #96]
    ldp x14, x15, [x0, #112]
    ldp x19, x20, [x0, #152]
    ldp x21, x22, [x0, #168]
    ldr x23, [x0, #184]
    ldp x26, x27, [x0, #208]
    ldp x28, x29, [x0, #224]
    ldr x30, [x0, #240]
    ldp x0, x1, [x0]
    ldp x16, x17, [x25], #16
    br  x16

// The engine's call of the program (thimble_call): the stream is entered
// at x1 with the program's x0 = x2, x1 = x3, sp = x4 and x28 that of the
// thread's last call of a function of the host's, and what the thread's
// state has of that call is kept here, with C's registers, until
// thimble_callbackreturn (a function of the host's, which the program
// calls on this stack: it returns from thimble_callback).
.globl SYM(thimble_callback)        // void thimble_callback(struct ctx *, pos, x0, x1, sp, x2, x3)
SYM(thimble_callback):
    sub sp, sp, #208
    stp x19, x20, [sp, #0]
    stp x21, x22, [sp, #16]
    stp x23, x24, [sp, #32]
    stp x25, x26, [sp, #48]
    stp x27, x28, [sp, #64]
    stp x29, x30, [sp, #80]
    stp d8, d9, [sp, #96]
    stp d10, d11, [sp, #112]
    stp d12, d13, [sp, #128]
    stp d14, d15, [sp, #144]
    mov x24, x0
    ldr x16, [x24, #HOSTSP]
    ldr x17, [x24, #GSP]
    stp x16, x17, [sp, #160]
    ldr x16, [x24, #X(28)]
    ldr x17, [x24, #X(30)]
    stp x16, x17, [sp, #176]
    mov x28, x16
    // (The call is not in a function of the engine's for the program,
    // which the thread may be in: incall.)
    ldr w16, [x24, #INCALL]
    str x16, [sp, #192]
    add x16, x24, #INCALL
    stlr wzr, [x16]
    mov x16, sp
    str x16, [x24, #HOSTSP]
    mov x25, x1
    mov sp, x4
    mov x0, x2
    mov x1, x3
    mov x2, x5
    mov x3, x6
    mov x29, #0
    mov x30, #0
    ldp x16, x17, [x25], #16
    br  x16

.globl SYM(thimble_callbackreturn)
SYM(thimble_callbackreturn):
    ldr x16, [sp, #192]
    add x17, x24, #INCALL
    stlr w16, [x17]
    ldp x16, x17, [sp, #160]
    str x16, [x24, #HOSTSP]
    // (x0 is the stack pointer that the program is to go on with, where
    // its goroutine made the call on its own stack: callbackFast.)
    cmp x0, #0
    csel x17, x17, x0, eq
    str x17, [x24, #GSP]
    ldp x16, x17, [sp, #176]
    str x16, [x24, #X(28)]
    str x17, [x24, #X(30)]
    ldp d8, d9, [sp, #96]
    ldp d10, d11, [sp, #112]
    ldp d12, d13, [sp, #128]
    ldp d14, d15, [sp, #144]
    ldp x19, x20, [sp, #0]
    ldp x21, x22, [sp, #16]
    ldp x25, x26, [sp, #48]
    ldp x27, x28, [sp, #64]
    ldp x29, x30, [sp, #80]
    ldp x23, x24, [sp, #32]
    add sp, sp, #208
    ret

// thimble_direct is what a program calls for a method of the engine's with
// the arguments in registers (see direct.inc): x0 to x15 and d0 to d7 are
// kept for thimble_direct_c, which leaves the result where they were.
.globl SYM(thimble_direct)
SYM(thimble_direct):
    stp x29, x30, [sp, #-208]!
    mov x29, sp
    stp x0, x1, [sp, #16]
    stp x2, x3, [sp, #32]
    stp x4, x5, [sp, #48]
    stp x6, x7, [sp, #64]
    stp x8, x9, [sp, #80]
    stp x10, x11, [sp, #96]
    stp x12, x13, [sp, #112]
    stp x14, x15, [sp, #128]
    stp d0, d1, [sp, #144]
    stp d2, d3, [sp, #160]
    stp d4, d5, [sp, #176]
    stp d6, d7, [sp, #192]
    add x0, sp, #16
    bl SYM(thimble_direct_c)
    ldp x0, x1, [sp, #16]
    ldp d0, d1, [sp, #144]
    ldp d2, d3, [sp, #160]
    ldp x29, x30, [sp], #208
    ret

// thimble_switch(from, to) goes on where to was left, and leaves from here:
// the registers that a function keeps are on the stack, whose pointer is
// what from and to hold (the host of a program in an engine runs the
// program's main on a stack of its own, see gdhost.inc).
.globl SYM(thimble_switch)
SYM(thimble_switch):
    sub sp, sp, #160
    stp x19, x20, [sp, #0]
    stp x21, x22, [sp, #16]
    stp x23, x24, [sp, #32]
    stp x25, x26, [sp, #48]
    stp x27, x28, [sp, #64]
    stp x29, x30, [sp, #80]
    stp d8, d9, [sp, #96]
    stp d10, d11, [sp, #112]
    stp d12, d13, [sp, #128]
    stp d14, d15, [sp, #144]
    mov x9, sp
    str x9, [x0]
    ldr x9, [x1]
    mov sp, x9
    ldp x19, x20, [sp, #0]
    ldp x21, x22, [sp, #16]
    ldp x23, x24, [sp, #32]
    ldp x25, x26, [sp, #48]
    ldp x27, x28, [sp, #64]
    ldp x29, x30, [sp, #80]
    ldp d8, d9, [sp, #96]
    ldp d10, d11, [sp, #112]
    ldp d12, d13, [sp, #128]
    ldp d14, d15, [sp, #144]
    add sp, sp, #160
    ret
