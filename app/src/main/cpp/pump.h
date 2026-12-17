#ifndef ZRELAY_PUMP_H
#define ZRELAY_PUMP_H

#define ZR_BATCH 65536
#define ZR_RESUME (-1)
#define ZR_TERMINAL (-2)
#define ZR_DRAINED_BASE 100
#define ZR_INTERRUPTED 1

#ifndef __ASSEMBLER__
#ifdef __cplusplus
extern "C" {
#endif

/* Borrow two blocking TCP descriptors and a private, empty blocking pipe.
 * No flag changes or ownership transfer. Block SIGPIPE on the I/O thread for
 * splice() with the guard in sigpipe.h. Cancel by shutting down both sockets.
 *
 * >0  fully spliced batch, 0 EOF, -1 resume normal reads (nothing consumed)
 * -2  terminal I/O error, abandon the pipe and connection
 * -(100+n) all n bytes delivered, resume normal reads from the next batch
 */
int zr_pump(int src, int dst, int pipe_read, int pipe_write);

#ifdef __cplusplus
}
#endif
#endif
#endif
