// Every state of the window, for the self-test and for captures.
#pragma once

int self_test(void);
#ifdef ZRELAY_RENDER
int render_states(const char *directory);
#endif
