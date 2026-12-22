"""Interrupt reading or move one control forward on the isolated Xvfb screen, with no text input."""
import os
import sys
from ctypes import CDLL, c_char_p, c_int, c_ubyte, c_uint, c_ulong, c_void_p
from time import sleep

if os.environ.get("DISPLAY") != ":99" or os.environ.get("XDG_RUNTIME_DIR") != "/tmp/orca-qa-runtime":
    raise SystemExit("This test only runs inside the disposable Orca desktop")

# No text, arbitrary key codes or combinations are supported.
keys = {'tab': 0xff09, 'stop': 0xffe3}  # Tab and left Control
if len(sys.argv) != 2 or sys.argv[1] not in keys:
    raise SystemExit("Choose tab or stop")

x = CDLL('libX11.so.6')
test = CDLL('libXtst.so.6')
x.XOpenDisplay.argtypes = [c_char_p]
x.XOpenDisplay.restype = c_void_p
x.XKeysymToKeycode.argtypes = [c_void_p, c_ulong]
x.XKeysymToKeycode.restype = c_ubyte
x.XSync.argtypes = [c_void_p, c_int]
x.XCloseDisplay.argtypes = [c_void_p]
test.XTestFakeKeyEvent.argtypes = [c_void_p, c_uint, c_int, c_ulong]
display = x.XOpenDisplay(b':99')
if not display:
    raise SystemExit('QA display not available')
try:
    key = x.XKeysymToKeycode(display, keys[sys.argv[1]])
    for pressed in (1, 0):
        if not key or not test.XTestFakeKeyEvent(display, key, pressed, 0):
            raise SystemExit('Desktop key event failed')
        x.XSync(display, 0)
        if pressed:
            sleep(0.08)
finally:
    x.XCloseDisplay(display)
