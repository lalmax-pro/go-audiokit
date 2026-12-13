// Developer utility. Send synthetic mono AAC-LC packets through the public
// decoder API. No private headers, decoder sources or internal tables.
#include <libavcodec/avcodec.h>
#include <libavutil/log.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
static AVCodecContext *ctx;
static AVFrame *frame;
static AVPacket *pkt;
static uint8_t data[8192];
static int pos, matches, scaleSym, scaleLen;
static double base[4][2048], coeff[4];
static void put(int v, int n) {
  for (int i = n - 1; i >= 0; i--, pos++)
    data[pos / 8] |= ((v >> i) & 1) << (7 - pos % 8);
}
static void setup(int rate) {
  if (ctx)
    avcodec_free_context(&ctx);
  const AVCodec *codec = avcodec_find_decoder(AV_CODEC_ID_AAC);
  ctx = avcodec_alloc_context3(codec);
  ctx->extradata_size = 2;
  ctx->extradata = av_mallocz(2 + AV_INPUT_BUFFER_PADDING_SIZE);
  ctx->extradata[0] = 16 + rate / 2;
  ctx->extradata[1] = (rate % 2) * 128 + 8;
  if (avcodec_open2(ctx, codec, NULL) < 0)
    abort();
}
static void begin(int shortWindow, int bands) {
  memset(data, 0, sizeof data);
  pos = 0;
  put(0, 7);
  put(140, 8);
  put(0, 1);
  put(shortWindow ? 2 : 0, 2);
  put(0, 1);
  put(bands, shortWindow ? 4 : 6);
  put(0, shortWindow ? 7 : 1);
}
static int submit(void) {
  put(7, 3);
  pkt->size = (pos + 7) / 8;
  if (avcodec_send_packet(ctx, pkt) < 0 ||
      avcodec_receive_frame(ctx, frame) < 0)
    return 0;
  return frame->nb_samples == 1024;
}
static int zero(void) {
  begin(0, 0);
  put(0, 3);
  return submit();
}
static int decode(void) {
  // Marker after the spectral payload. A misaligned parse will generally
  // run out of data in the ancillary element.
  put(4, 3);
  put(0, 5);
  put(2, 8);
  put(0, 16);
  if (!submit())
    return 0;
  for (int bin = 0; bin < 4; bin++) {
    double v = 0;
    for (int n = 0; n < 1024; n++)
      v += base[bin][n] * ((float *)frame->data[0])[n];
    coeff[bin] = v;
  }
  if (!zero()) {
    setup(3);
    zero();
    return 0;
  }
  for (int bin = 0; bin < 4; bin++) {
    double v = coeff[bin];
    for (int n = 0; n < 1024; n++)
      v += base[bin][1024 + n] * ((float *)frame->data[0])[n];
    coeff[bin] = v * 64;
  }
  return 1;
}
static int size[12] = {121, 81, 81, 81, 81, 81, 81, 64, 64, 169, 169, 289};
static int trial(int cb, int code, int len, int nsign, int esc) {
  begin(0, 1);
  put(cb ? cb : 1, 4);
  put(1, 5);
  if (!cb)
    put(code, len);
  else
    put(0, 1);
  put(0, 3);
  if (!cb)
    put(scaleSym, scaleLen);
  else
    for (int i = 0; i < (cb > 4 ? 2 : 1); i++) {
      put(code, len);
      put(0, nsign);
      put(0, 5 * esc);
    }
  if (!decode()) {
    setup(3);
    zero();
    return 0;
  }
  if (!cb) {
    double k = 4 * log2(fabs(coeff[0]));
    int delta = isfinite(k) ? (int)round(k) : 1000;
    if (delta < -60 || delta > 60 || fabs(k - delta) > 0.001)
      return 0;
    printf("0 %d %d %d\n", code, len, delta);
    return 1;
  }
  int q[4], signs = 0, escapes = 0, uns = cb == 3 || cb == 4 || cb >= 7,
            width = cb > 4 ? 2 : 4;
  for (int i = 0; i < 4; i++) {
    double v = copysign(pow(fabs(coeff[i]), 0.75), coeff[i]);
    if (!isfinite(v) || fabs(v) > 16.001 || fabs(v - round(v)) > 0.005)
      return 0;
    q[i] = (int)round(v);
    if (i >= width && q[i] != q[i - width])
      return 0;
    if (uns && q[i] < 0)
      return 0;
    if (i < width) {
      signs += uns && q[i] != 0;
      escapes += q[i] == 16;
    }
  }
  if (signs != nsign || escapes != esc)
    return 0;
  if (cb == 1 && q[0] == 1 && !q[1] && !q[2] && !q[3]) {
    scaleSym = code;
    scaleLen = len;
  }
  printf("%d %d %d %d %d %d %d\n", cb, code, len, q[0], q[1], q[2], q[3]);
  return 1;
}
static void search(int cb, int code, int len) {
  if (len > 0) {
    int maxsign = cb == 3 || cb == 4 ? 4 : cb >= 7 ? 2 : 0;
    for (int n = 0; n <= maxsign; n++)
      for (int e = 0; e <= (cb == 11 ? n : 0); e++) {
        if (trial(cb, code, len, n, e)) {
          matches++;
          return;
        }
      }
  }
  if (len >= (cb == 0 ? 19 : 16)) {
    fprintf(stderr, "no match %d %d %d\n", cb, code, len);
    exit(2);
  }
  search(cb, 2 * code, len + 1);
  search(cb, 2 * code + 1, len + 1);
}
int main(void) {
  av_log_set_level(AV_LOG_QUIET);
  pkt = av_packet_alloc();
  frame = av_frame_alloc();
  pkt->data = data;
  setup(3);
  for (int i = 0; i < 4; i++)
    for (int n = 0; n < 2048; n++)
      base[i][n] = cos(M_PI / 1024 * (n + 512.5) * (i + 0.5)) *
                   sin(M_PI / 2048 * (n + 0.5));
  if (!zero())
    abort();
  for (int i = 1; i <= 12; i++) {
    int cb = i % 12;
    matches = 0;
    search(cb, 0, 0);
    fprintf(stderr, "book %d %d of %d\n", cb, matches, size[cb]);
    if (matches != size[cb])
      return 2;
  }
  avcodec_free_context(&ctx);
  av_frame_free(&frame);
  av_packet_free(&pkt);
  return 0;
}
