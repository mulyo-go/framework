package console

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type MakeAuthConsole struct{}

func init() {
	Register(&MakeAuthConsole{})
}

func (c *MakeAuthConsole) Name() string        { return "make:auth" }
func (c *MakeAuthConsole) Aliases() []string   { return []string{"make-auth"} }
func (c *MakeAuthConsole) Usage() string       { return "[--force]" }
func (c *MakeAuthConsole) Description() string { return "scaffold authentication module (Controller, Views, and users migration)" }

func (c *MakeAuthConsole) Run(args []string) error {
	force := false
	for _, a := range args {
		a = strings.TrimSpace(a)
		if a == "--force" || a == "-f" {
			force = true
		}
	}

	rootModule := getRootModuleName()
	ctrlDir := filepath.Join("Module", "Auth", "Controller")
	viewDir := filepath.Join("Module", "Auth", "View")
	migDir := filepath.Join("database", "migrations")

	_ = os.MkdirAll(ctrlDir, 0755)
	_ = os.MkdirAll(viewDir, 0755)
	_ = os.MkdirAll(migDir, 0755)

	ctrlPath := filepath.Join(ctrlDir, "AuthController.go")
	loginPath := filepath.Join(viewDir, "Login.gbr.html")
	regPath := filepath.Join(viewDir, "Register.gbr.html")

	if !force {
		for _, p := range []string{ctrlPath, loginPath, regPath} {
			if _, err := os.Stat(p); err == nil {
				return fmt.Errorf("file already exists: %s (use --force to overwrite)", p)
			}
		}
	}

	ctrlContent := fmt.Sprintf(`package controller

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/auth"
	"github.com/mulyo-go/framework/helper"
	"github.com/mulyo-go/framework/validation"
	controllers "%s/app/Http/Controllers"
)

type AuthController struct {
	controllers.BaseController
}

type loginRequest struct {
	Email    string `+"`form:\"email\" json:\"email\" validate:\"required,email\"`"+`
	Password string `+"`form:\"password\" json:\"password\" validate:\"required\"`"+`
}

type registerRequest struct {
	Name     string `+"`form:\"name\" json:\"name\" validate:\"required,min=2\"`"+`
	Email    string `+"`form:\"email\" json:\"email\" validate:\"required,email\"`"+`
	Password string `+"`form:\"password\" json:\"password\" validate:\"required,min=6\"`"+`
}

func (c *AuthController) Login(ctx *gin.Context) {
	if ctx.Request.Method == http.MethodGet {
		c.Render(ctx, "Auth/View/Login", gin.H{"Title": "Login"})
		return
	}
	var req loginRequest
	if _, ok := validation.Validate(ctx, &req); !ok {
		return
	}
	if _, err := auth.Attempt(ctx, c.DB(), req.Email, req.Password); err != nil {
		helper.ResponseRedirectBack(ctx, "/auth/login", "error", err.Error())
		return
	}
	helper.ResponseRedirect(ctx, "/", "success", "Login berhasil!")
}

func (c *AuthController) Register(ctx *gin.Context) {
	if ctx.Request.Method == http.MethodGet {
		c.Render(ctx, "Auth/View/Register", gin.H{"Title": "Register"})
		return
	}
	var req registerRequest
	if _, ok := validation.Validate(ctx, &req); !ok {
		return
	}
	if !validation.Unique(c.DB(), "users", "email", req.Email) {
		helper.ResponseRedirectBack(ctx, "/auth/register", "error", "Email sudah terdaftar.")
		return
	}
	hashed, err := helper.HashPassword(req.Password)
	if err != nil {
		helper.ResponseRedirectBack(ctx, "/auth/register", "error", "Gagal memproses password.")
		return
	}
	now := time.Now().Unix()
	res := c.DB().Table("users").Create(map[string]any{
		"name":       req.Name,
		"email":      req.Email,
		"password":   hashed,
		"role":       "user",
		"created_at": now,
		"updated_at": now,
	})
	if res.Error != nil {
		helper.ResponseRedirectBack(ctx, "/auth/register", "error", "Gagal membuat akun.")
		return
	}
	helper.ResponseRedirect(ctx, "/auth/login", "success", "Registrasi berhasil, silakan login.")
}

func (c *AuthController) Logout(ctx *gin.Context) {
	auth.Logout(ctx)
	helper.ResponseRedirect(ctx, "/auth/login", "info", "Anda telah logout.")
}
`, rootModule)

	loginView := `{{ define "content" }}
<div class="row justify-content-center py-5">
    <div class="col-md-5">
        <div class="card border-0 shadow-sm rounded-4">
            <div class="card-body p-4">
                <h3 class="fw-bold mb-3">Login</h3>
                <form method="POST" action="/auth/login">
                    @csrf
                    <div class="mb-3">
                        <label class="form-label">Email</label>
                        <input type="email" name="email" class="form-control" value="{{ old .Old "email" "" }}" required>
                        @error('email')
                        <div class="text-danger small mt-1">{{ . }}</div>
                        @enderror
                    </div>
                    <div class="mb-3">
                        <label class="form-label">Password</label>
                        <input type="password" name="password" class="form-control" required>
                        @error('password')
                        <div class="text-danger small mt-1">{{ . }}</div>
                        @enderror
                    </div>
                    <button type="submit" class="btn btn-primary w-100">Sign In</button>
                </form>
                <div class="text-center mt-3 small">
                    Belum punya akun? <a href="/auth/register">Daftar</a>
                </div>
            </div>
        </div>
    </div>
</div>
{{ end }}
`

	registerView := `{{ define "content" }}
<div class="row justify-content-center py-5">
    <div class="col-md-5">
        <div class="card border-0 shadow-sm rounded-4">
            <div class="card-body p-4">
                <h3 class="fw-bold mb-3">Register</h3>
                <form method="POST" action="/auth/register">
                    @csrf
                    <div class="mb-3">
                        <label class="form-label">Nama</label>
                        <input type="text" name="name" class="form-control" value="{{ old .Old "name" "" }}" required>
                        @error('name')
                        <div class="text-danger small mt-1">{{ . }}</div>
                        @enderror
                    </div>
                    <div class="mb-3">
                        <label class="form-label">Email</label>
                        <input type="email" name="email" class="form-control" value="{{ old .Old "email" "" }}" required>
                        @error('email')
                        <div class="text-danger small mt-1">{{ . }}</div>
                        @enderror
                    </div>
                    <div class="mb-3">
                        <label class="form-label">Password</label>
                        <input type="password" name="password" class="form-control" required>
                        @error('password')
                        <div class="text-danger small mt-1">{{ . }}</div>
                        @enderror
                    </div>
                    <button type="submit" class="btn btn-primary w-100">Create Account</button>
                </form>
                <div class="text-center mt-3 small">
                    Sudah punya akun? <a href="/auth/login">Login</a>
                </div>
            </div>
        </div>
    </div>
</div>
{{ end }}
`

	ts := time.Now().Format("2006_01_02_150405")
	migName := ts + "_create_users_table"
	migPath := filepath.Join(migDir, migName+".go")
	migContent := fmt.Sprintf(`package migrations

import (
	"github.com/mulyo-go/framework/database/migration"
	"github.com/mulyo-go/framework/database/schema"
	"gorm.io/gorm"
)

func init() {
	migration.Register("%s",
		func(db *gorm.DB) error {
			return schema.Create(db, "users", func(table *schema.Blueprint) {
				table.ID()
				table.String("name", 150).NotNull()
				table.String("email", 191).Unique().NotNull()
				table.String("password", 255).NotNull()
				table.String("role", 50).Default("user")
				table.Timestamps()
			})
		},
		func(db *gorm.DB) error {
			return schema.DropIfExists(db, "users")
		},
	)
}
`, migName)

	if err := os.WriteFile(ctrlPath, []byte(ctrlContent), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(loginPath, []byte(loginView), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(regPath, []byte(registerView), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(migPath, []byte(migContent), 0644); err != nil {
		return err
	}

	autoRegisterController("Auth", "AuthController")
	fmt.Println("✅ Auth scaffolding generated:")
	fmt.Println("   📄", ctrlPath)
	fmt.Println("   📄", loginPath)
	fmt.Println("   📄", regPath)
	fmt.Println("   📄", migPath)
	return nil
}
