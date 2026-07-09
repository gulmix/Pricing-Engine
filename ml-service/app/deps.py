from functools import lru_cache
from .store import ModelStore

@lru_cache(maxsize=1)
def get_store() -> ModelStore:
    return ModelStore()