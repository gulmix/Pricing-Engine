package http

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulmix/pricing-engine/internal/service"
	"github.com/gulmix/pricing-engine/internal/transport/http/handler"
	"github.com/gulmix/pricing-engine/internal/transport/http/middleware"
	"go.uber.org/zap"
)

func NewRouter(log *zap.Logger, plSvc *service.PriceListService, ruleSvc *service.RuleService, evalSvc *service.EvaluationService) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(middleware.Logger(log), middleware.Recovery(log), middleware.CORS())

	v := validator.New()

	v1 := r.Group("/api/v1")
	{
		evalH := handler.NewEvaluateHandler(evalSvc, v)
		v1.POST("/evaluate", evalH.Handle)

		plH := handler.NewPriceListHandler(plSvc, v)
		ruleH := handler.NewRuleHandler(ruleSvc, v)

		pl := v1.Group("/price-lists")
		{
			pl.GET("", plH.List)
			pl.POST("", plH.Create)
			pl.GET("/:id", plH.GetByID)
			pl.PUT("/:id", plH.Update)
			pl.DELETE("/:id", plH.Delete)

			pl.GET("/:id/items", plH.ListItems)
			pl.POST("/:id/items", plH.CreateItem)

			pl.GET("/:id/rules", ruleH.List)
			pl.POST("/:id/rules", ruleH.Create)
			pl.GET("/:id/rules/:ruleId", ruleH.GetByID)
			pl.PUT("/:id/rules/:ruleId", ruleH.Update)
			pl.DELETE("/:id/rules/:ruleId", ruleH.Delete)
		}
	}

	return r
}
