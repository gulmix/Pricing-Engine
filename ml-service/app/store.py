from __future__ import annotations
import os
from pathlib import Path

from .config import settings
from .model import DemandModel

class ModelStore:
    """Загрузка/сохранение моделей по SKU. local или s3."""

    def __init__(self):
        self.backend = settings.model_store
        self._cache: dict[str, DemandModel] = {}
        if self.backend == "local":
            Path(settings.model_dir).mkdir(parents=True, exist_ok=True)
        elif self.backend == "s3":
            import boto3
            self._s3 = boto3.client("s3", region_name=settings.aws_region)

    def _key(self, sku: str) -> str:
        safe = sku.replace("/", "_")
        if self.backend == "local":
            return os.path.join(settings.model_dir, f"{safe}.joblib")
        return f"{settings.s3_prefix}{safe}.joblib"
    
    def load(self, sku: str) -> DemandModel | None:
        if sku in self._cache:
            return self._cache[sku]
        try:
            if self.backend == "local":
                path = self._key(sku)
                if not os.path.exists(path):
                    return None
                with open(path, "rb") as f:
                    model = DemandModel.from_bytes(f.read())
            else:
                obj = self._s3.get_object(Bucket=settings.s3_bucket, Key=self._key(sku))
                model = DemandModel.from_bytes(obj["Body"].read())
        except Exception:
            return None
        self._cache[sku] = model
        return model
    
    def save(self, sku: str, model: DemandModel) -> None:
        data = model.to_bytes()
        if self.backend == "local":
            with open(self._key(sku), "wb") as f:
                f.write(data)
        else:
            self._s3.put_object(Bucket=settings.s3_bucket, Key=self._key(sku), Body=data)
        self._cache[sku] = model