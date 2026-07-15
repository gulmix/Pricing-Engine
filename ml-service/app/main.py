import logging
from datetime import datetime, timezone

from fastapi import Depends, FastAPI
from pythonjsonlogger import jsonlogger

from .config import settings
from .deps import get_store
from .model import DemandModel, forecast
from .schemas import (
    DailyPoint,
    ForecastRequest, ForecastResponse,
    TrainRequest, TrainResponse,
)
from .store import ModelStore

handler = logging.StreamHandler()
handler.setFormatter(jsonlogger.JsonFormatter("%(asctime)s %(levelname)s %(name)s %(message)s"))
logging.basicConfig(level=settings.log_level, handlers=[handler])
log = logging.getLogger("ml-service")

app = FastAPI(title="Pricing Engine - Demand Forecasting", version="1.0.0")


@app.get("/health")
def health():
    return {"status": "ok", "store": settings.model_store}


@app.post("/forecast", response_model=ForecastResponse)
def forecast_endpoint(req: ForecastRequest, store: ModelStore = Depends(get_store)):
    model = store.load(req.sku)
    history = [p.model_dump() for p in req.sales_history]
    result = forecast(model, req.horizon_days, req.client.model_dump(), history)

    log.info("forecast", extra={"sku": req.sku, "model": result["model"], "horizon": req.horizon_days})

    return ForecastResponse(
        sku=req.sku,
        horizon_days=req.horizon_days,
        predicted_demand=round(result["sum_p50"], 4),
        daily_mean=round(result["daily_mean"], 4),
        confidence_interval=(round(result["sum_p10"], 4), round(result["sum_p90"], 4)),
        model=result["model"],
        model_version=result.get("version"),
        daily=[
            DailyPoint(
                day=d["day"],
                p10=round(d["p10"], 4),
                p50=round(d["p50"], 4),
                p90=round(d["p90"], 4),
            )
            for d in result["daily"]
        ],
    )


@app.post("/train", response_model=TrainResponse)
def train_endpoint(req: TrainRequest, store: ModelStore = Depends(get_store)):
    history = [p.model_dump() for p in req.history]
    model = DemandModel.train(history)
    store.save(req.sku, model)

    log.info("trained", extra={"sku": req.sku, "version": model.version, "n_samples": len(history)})

    return TrainResponse(
        sku=req.sku,
        model_version=model.version,
        n_samples=len(history),
        trained_at=datetime.now(timezone.utc).isoformat(),
    )