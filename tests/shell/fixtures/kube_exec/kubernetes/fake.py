import os
import time


def record(*fields):
    with open(os.environ["CALLS"], "a") as log:
        log.write(" ".join(fields) + "\n")


def block_if(point):
    if os.environ.get("BLOCK_AT") == point:
        open(os.environ["READY"], "w").close()
        time.sleep(30)
