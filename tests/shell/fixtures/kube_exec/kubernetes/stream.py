from kubernetes import fake


class Response:
    def __init__(self, name):
        self.name = name
        self.open = True

    def is_open(self):
        return self.open

    def update(self, timeout):
        fake.block_if("exec")
        self.open = False

    def peek_stdout(self):
        return True

    def read_stdout(self):
        return "out from " + self.name

    def peek_stderr(self):
        return False


def stream(func, name, namespace, command, **kwargs):
    fake.record("exec", name, namespace, *command)
    return Response(name)
