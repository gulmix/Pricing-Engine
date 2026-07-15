package forecast

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gulmix/pricing-engine/internal/domain"
)

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{
		baseURL: baseURL,
		http:    &http.Client{Timeout: timeout},
	}
}

type forecastReq struct {
	SKU          string              `json:"sku"`
	Client       clientAttrs         `json:"client"`
	HorizonDays  int                 `json:"horizon_days"`
	SalesHistory []domain.SalesPoint `json:"sales_history"`
}

type clientAttrs struct {
	Segment      string  `json:"segment"`
	TenureMonths int     `json:"tenure_months"`
	AnnualVolume float64 `json:"annual_volume"`
}

type forecastResp struct {
	PredictedDemand    float64                `json:"predicted_demand"`
	DailyMean          float64                `json:"daily_mean"`
	ConfidenceInterval [2]float64             `json:"confidence_interval"`
	HorizonDays        int                    `json:"horizon_days"`
	Model              string                 `json:"model"`
	ModelVersion       string                 `json:"model_version"`
	Daily              []domain.ForecastPoint `json:"daily"`
}

func (c *Client) Forecast(ctx context.Context, in domain.ForecastInput) (*domain.DemandForecast, error) {
	body, _ := json.Marshal(forecastReq{
		SKU: in.SKU,
		Client: clientAttrs{
			Segment:      in.Client.Segment,
			TenureMonths: in.Client.TenureMonths,
			AnnualVolume: in.Client.AnnualVolume,
		},
		HorizonDays:  in.HorizonDays,
		SalesHistory: in.History,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/forecast", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ml service: status %d", resp.StatusCode)
	}

	var r forecastResp
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}

	return &domain.DemandForecast{
		PredictedDemand:    r.PredictedDemand,
		DailyMean:          r.DailyMean,
		ConfidenceInterval: r.ConfidenceInterval,
		HorizonDays:        r.HorizonDays,
		Model:              r.Model,
		ModelVersion:       r.ModelVersion,
		Daily:              r.Daily,
	}, nil
}
