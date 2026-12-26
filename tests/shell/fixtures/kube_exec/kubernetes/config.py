from kubernetes import fake


def load_incluster_config():
    fake.block_if("load")
