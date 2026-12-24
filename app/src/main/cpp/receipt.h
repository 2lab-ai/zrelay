#ifndef ZRELAY_RECEIPT_H
#define ZRELAY_RECEIPT_H

#include <stdint.h>

/* Twice the bytes of a TCP socket that the other end confirmed, plus one if it
 * did not confirm all that was written. -1 if the kernel does not say. */
int64_t zr_confirmed(int socket);

#endif
