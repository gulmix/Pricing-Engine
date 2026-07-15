from datetime import date
from typing import Literal
from pydantic import BaseModel, Field

class ClientAttrs(BaseModel):
    segment: str = "default"
    tenure_months: int = 0
    annual_volume: float = 0.0

class SalesPoint(BaseModel):
    day: date
    qty: float

class DailyPoint(BaseModel):
    day: str
    p10: float
    p50: float
    p90: float

class ForecastRequest(BaseModel):
    sku: str = Field(..., min_length=1)
    client: ClientAttrs = ClientAttrs()
    horizon_days: int = Field(default=30, ge=1, le=365)
    sales_history: list[SalesPoint] = []

class ForecastResponse(BaseModel):
    sku: str
    horizon_days: int
    predicted_demand: float
    daily_mean: float
    confidence_interval: tuple[float, float]
    model: Literal["trained", "fallback"]
    model_version: str | None = None
    daily: list[DailyPoint] = []

class TrainPoint(BaseModel):
    day: date
    qty: float
    segment: str = "default"
    tenure_months: int = 0
    annual_volume: float = 0.0

class TrainRequest(BaseModel):
    sku: str = Field(..., min_length=1)
    history: list[TrainPoint] = Field(..., min_length=10)

class TrainResponse(BaseModel):
    sku: str
    model_version: str
    n_samples: int
    trained_at: str