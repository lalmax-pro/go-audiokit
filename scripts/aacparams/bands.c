#define main test_words
#include "probe.c"
#undef main
int main(void) {
  av_log_set_level(AV_LOG_QUIET);
  pkt = av_packet_alloc();
  frame = av_frame_alloc();
  pkt->data = data;
  for (int sr = 0; sr < 13; sr++)
    for (int sh = 0; sh < 2; sh++) {
      printf("%d %d", sr, sh);
      int last = 0;
      for (int b = 1; b <= (sh ? 15 : 52); b++) {
        int found = 0;
        for (int cnt = last + 1; cnt <= (sh ? 32 : 256); cnt++) {
          if (cnt - last > 32)
            break;
          int passed = 1;
          for (int m = 0; m < 2; m++) {
            setup(sr);
            begin(sh, b);
            int lim = sh ? 7 : 31;
            put(1, 4);
            int left = b;
            while (left >= lim) {
              put(lim, sh ? 3 : 5);
              left -= lim;
            }
            put(left, sh ? 3 : 5);
            if (sh)
              for (int i = 1; i < 8; i++) {
                put(0, 4);
                left = b;
                while (left >= 7) {
                  put(7, 3);
                  left -= 7;
                }
                put(left, 3);
              }
            for (int i = 0; i < b; i++)
              put(0, 1);
            put(0, 3);
            for (int i = 0; i < cnt; i++)
              put(m ? 16 : 0, m ? 5 : 1);
            put(4, 3);
            put(0, 5);
            put(3, 8);
            put(m ? 0x33a7b1 : 0, 24);
            if (!submit()) {
              passed = 0;
              break;
            }
          }
          if (passed) {
            printf(" %d", cnt * 4);
            last = cnt;
            found = 1;
            break;
          }
        }
        if (!found)
          break;
      }
      printf("\n");
    }
  avcodec_free_context(&ctx);
  av_frame_free(&frame);
  av_packet_free(&pkt);
  return 0;
}
