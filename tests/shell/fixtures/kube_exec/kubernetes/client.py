from types import SimpleNamespace as NS

from kubernetes import fake


class CoreV1Api:
    def list_namespaced_pod(self, namespace, label_selector):
        fake.record("list", namespace, label_selector)
        fake.block_if("list")
        return NS(items=[NS(metadata=NS(name=n)) for n in ("pod-a", "pod-b")])

    def connect_get_namespaced_pod_exec(self):
        pass
