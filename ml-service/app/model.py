from __future__ import annotations
import io
from datetime import datetime, timezone

import joblib
import numpy as np
import pandas as pd
from sklearn.ensemble import HistGradientBoostingRegressor

from .features import build_future_frame, build_training_frame, FEATURE_COLUMNS, KNOWN_SEGMENTS

QUANTIlES = {"p10": 0.1, "p50": 0.5, "p90": 0.9}


def _feature_matrix(df: pd.DataFrame) -> pd.DataFrame:
    cols = FEATURE_COLUMNS + [f"segment_{s}" for s in KNOWN_SEGMENTS]
    for c in cols:
        if c not in df.columns:
            df[c] = 0.0
    return df[cols]

class DemandModel:
    """Три квантильные модели: p10/p50/p90."""

    def __init__(self, models: dict, version: str):
        self.models = models
        self.version = version

    @classmethod
    def train(cls, history: list[dict]) -> "DemandModel":
        frame = build_training_frame(history)
        y = frame["qty"].to_numpy()
        X = _feature_matrix(frame.drop(columns=["qty"]))

        models = {}
        for name, q in QUANTIlES.items():
            reg = HistGradientBoostingRegressor(loss="quantile", quantile=q, max_iter=200, learning_rate=0.05, max_depth=4, min_samples_leaf=5, random_state=42)
            reg.fit(X, y)
            models[name] = reg
        
        version = datetime.now(timezone.utc).strftime("%Y%m%d%H%M%S")
        return cls(models, version)
    
    def predict(self, future: pd.DataFrame) -> dict:
        X = _feature_matrix(future)
        p10 = np.clip(self.models["p10"].predict(X), 0, None)
        p50 = np.clip(self.models["p50"].predict(X), 0, None)
        p90 = np.clip(self.models["p90"].predict(X), 0, None)
        return {
            "daily_p50": p50,
            "sum_p10": float(p10.sum()),
            "sum_p50": float(p50.sum()),
            "sum_p90": float(p90.sum()),
            "daily_mean": float(p50.mean()) if len(p50) else 0.0,
        }
    
    def to_bytes(self) -> bytes:
        buf = io.BytesIO()
        joblib.dump({"models": self.models, "version": self.version}, buf)
        return buf.getvalue()
    
    @classmethod
    def from_bytes(cls, data: bytes) -> "DemandModel":
        obj = joblib.load(io.BytesIO(data))
        return cls(obj["models"], obj["version"])
    

def fallback_forecast(horizon: int, sales_history: list[dict]) -> dict:
    """Без модели: среднее по истории ±50%."""
    qtys = [p["qty"] for p in sales_history] if sales_history else []
    daily = float(np.mean(qtys)) if qtys else 0.0
    total = daily * horizon
    return {
        "daily_mean": daily,
        "sum_p50": total,
        "sum_p10": total * 0.5,
        "sum_p90": total * 1.5,
    }

def forecast(model: DemandModel | None, req_horizon: int, client: dict, sales_history: list[dict]) -> dict:
    if model is None:
        out = fallback_forecast(req_horizon, sales_history)
        out["model"] = "fallback"
        out["version"] = None

    recent = [p["qty"] for p in sales_history]
    last_day = (pd.to_datetime(max(p["day"] for p in sales_history)) if sales_history else pd.Timestamp.utcnow().normalize())
    future = build_future_frame(last_day, req_horizon, client, recent)
    pred = model.predict(future)
    pred["model"] = "trained"
    pred["version"] = model.version
    return pred