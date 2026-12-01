package dispatcher

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

type dummyController struct {
	_Show struct{} `route:"show/:category/:id"`
}

func (d *dummyController) Show(c *gin.Context) {
	_ = d._Show
	c.String(200, PathParam(c, "category")+":"+PathParam(c, "id")+":"+PathParam(c, 1))
}

func TestDispatcherParamRoutesAndPathParam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	controllerRegistry["Demo.DummyController"] = reflect.TypeOf(dummyController{})
	RegisterParamRoute("Demo.DummyController", "Show", "/:category/:id")

	if !CheckPathParamCount("Demo.DummyController", "Show", 2) {
		t.Fatal("expected param count 2 to be valid")
	}
	if CheckPathParamCount("Demo.DummyController", "Show", 1) {
		t.Fatal("expected param count 1 to be invalid")
	}

	r := gin.New()
	r.GET("/demo/dummy/show/:cat/:id", func(c *gin.Context) {
		c.Set("_auto_path_params", []string{c.Param("cat"), c.Param("id")})
		c.Set("_auto_param_names", GetParamNames("Demo.DummyController", "Show"))
		if !Dispatch(c, "Demo", "DummyController", "Show") {
			c.Status(404)
		}
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/demo/dummy/show/books/42", nil))
	if w.Code != 200 || w.Body.String() != "books:42:42" {
		t.Fatalf("unexpected response: %d %q", w.Code, w.Body.String())
	}
}

type guardedController struct {
	_Store struct{} `route:"store" method:"POST"`
}

func (g *guardedController) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{
		func(c *gin.Context) {
			if c.GetHeader("X-Allow") != "yes" {
				c.AbortWithStatus(http.StatusUnauthorized)
				return
			}
		},
	}
}

func (g *guardedController) Store(c *gin.Context) {
	_ = g._Store
	c.String(201, "stored")
}

func TestDispatcherMethodConstraintAndMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	controllerRegistry["Shop.GuardedController"] = reflect.TypeOf(guardedController{})
	methodConstraintRegistry["Shop.GuardedController.Store"] = map[string]bool{"POST": true}

	r := gin.New()
	r.Any("/shop/guarded/store", func(c *gin.Context) {
		if !Dispatch(c, "Shop", "GuardedController", "Store") {
			c.Status(404)
		}
	})

	// GET rejected with 405
	wGet := httptest.NewRecorder()
	r.ServeHTTP(wGet, httptest.NewRequest(http.MethodGet, "/shop/guarded/store", nil))
	if wGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET on POST-only action, got %d", wGet.Code)
	}

	// POST without X-Allow rejected by ControllerMiddleware (401)
	wNoAuth := httptest.NewRecorder()
	r.ServeHTTP(wNoAuth, httptest.NewRequest(http.MethodPost, "/shop/guarded/store", nil))
	if wNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 from ControllerMiddleware, got %d", wNoAuth.Code)
	}

	// POST with X-Allow succeeds (201)
	wOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/shop/guarded/store", nil)
	reqOK.Header.Set("X-Allow", "yes")
	r.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusCreated || wOK.Body.String() != "stored" {
		t.Fatalf("expected 201 stored, got %d %q", wOK.Code, wOK.Body.String())
	}
}
