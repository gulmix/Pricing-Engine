import numpy as np
import pandas as pd

FEATURE_COLUMNS = [
    "dow", "month", "dow_sin", "dow_cos", "month_sin", "month_cos", "tenure_months", "annual_volume", "lag_7_mean", "lag_30_mean"
]

KNOWN_SEGMENTS = ["default", "smb", "enterprise", "vip"]

def _calendar(d: pd.Timestamp) -> dict:
    dow = d.dayofweek
    month = d.month
    return {
        "dow": dow,
        "month": month,
        "dow_sin": np.sin(2 * np.pi * dow / 7),
        "dow_cos": np.cos(2 * np.pi * dow / 7),
        "month_sin": np.sin(2 * np.pi * month / 12),
        "month_cos": np.cos(2 * np.pi * month / 12),
    }

def _segment_onehot(segment: str) -> dict:
    seg = segment if segment in KNOWN_SEGMENTS else "default"
    return {f"segment_{s}": float(s == seg) for s in KNOWN_SEGMENTS}

def build_training_frame(history: list[dict]) -> pd.DataFrame:
    """history: [{day, qty, segment, tenure_months, annual_volume}]"""
    df = pd.DataFrame(history)
    df["day"] = pd.to_datetime(df["day"])
    df = df.sort_values("day").reset_index(drop=True)

    df["lag_7_mean"] = df["qty"].rolling(7, min_periods=1).mean().shift(1).fillna(df["qty"].mean())
    df["lag_30_mean"] = df["qty"].rolling(30, min_periods=1).mean().shift(1).fillna(df["qty"].mean())

    cal = df["day"].apply(_calendar).apply(pd.Series)
    seg = df["segment"].apply(_segment_onehot).apply(pd.Series)
    out = pd.concat([df[["qty", "tenure_months", "annual_volume"]], cal, seg], axis=1)
    return out

def build_future_frame(last_day: pd.Timestamp, horizont: int, client: dict, recent_qty: list[float]) -> pd.DataFrame:
    lag_7 = float(np.mean(recent_qty[-7:])) if recent_qty else 0.0
    lag_30 = float(np.mean(recent_qty[-30:])) if recent_qty else 0.0
    rows = []

    for i in range(1, horizont + 1):
        d = last_day + pd.Timedelta(days=i)
        row = {
            "tenure_months": client.get("tenure_months", 0),
            "annual_volume": client.get("annual_volume", 0.0),
            "lag_7_mean": lag_7,
            "lag_30_mean": lag_30,
        }
        row.update(_calendar(d))
        row.update(_segment_onehot(client.get("segment", "default")))
        rows.append(row)
    return pd.DataFrame(rows)