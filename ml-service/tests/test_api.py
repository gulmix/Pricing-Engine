from datetime import date, timedelta
from fastapi.testclient import TestClient
from app.main import app

client = TestClient(app)


def test_health():
    r = client.get("/health")
    assert r.status_code == 200
    assert r.json()["status"] == "ok"


def test_forecast_fallback_without_model():
    r = client.post("/forecast", json={
        "sku": "NO-MODEL-SKU",
        "client": {"segment": "smb", "tenure_months": 5, "annual_volume": 1000},
        "horizon_days": 10,
        "sales_history": [{"day": "2026-06-01", "qty": 4}, {"day": "2026-06-02", "qty": 6}],
    })

    assert r.status_code == 200
    body = r.json()
    assert body["model"] == "fallback"
    assert body["predicted_demand"] == 50.0
    assert body["confidence_interval"][0] < body["confidence_interval"][1]


def test_train_then_forecast_trained():
    base = date(2026, 1, 1)
    history = [{
        "day": str(base + timedelta(days=i)),
        "qty": 10 + (i % 7),
        "segment": "enterprise", "tenure_months": 24, "annual_volume": 500000,
    } for i in range(120)]

    rt = client.post("/train", json={"sku": "T-1", "history": history})
    assert rt.status_code == 200

    rf = client.post("/forecast", json={
        "sku": "T-1",
        "client": {"segment": "enterprise", "tenure_months": 24, "annual_volume": 500000},
        "horizon_days": 14,
        "sales_history": [{"day": str(base + timedelta(days=i)), "qty": 10 + (i % 7)} for i in range(30)],
    })
    assert rf.status_code == 200
    assert rf.json()["model"] == "trained"
    assert rf.json()["predicted_demand"] > 0