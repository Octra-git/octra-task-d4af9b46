package routes

import (
	"encoding/json"
	"net/http"

	"backend/controllers"
	"backend/middleware"

	"github.com/gorilla/mux"
)

func SetupRoutes() http.Handler {
	r := mux.NewRouter()

	r.HandleFunc("/health", healthHandler).Methods("GET")
	r.HandleFunc("/ready", healthHandler).Methods("GET")

	api := r.PathPrefix("/api/v1").Subrouter()

	// Auth
	api.HandleFunc("/auth/register", controllers.Register).Methods("POST")
	api.HandleFunc("/auth/login", controllers.Login).Methods("POST")
	api.HandleFunc("/auth/refresh", controllers.RefreshToken).Methods("POST")

	// Protected
	protected := api.PathPrefix("").Subrouter()
	protected.Use(middleware.AuthMiddleware)

	protected.HandleFunc("/users/me", controllers.GetCurrentUser).Methods("GET")
	protected.HandleFunc("/users", controllers.ListUsers).Methods("GET")
	protected.HandleFunc("/users/{id}", controllers.GetUser).Methods("GET")
	protected.HandleFunc("/users/{id}", controllers.UpdateUser).Methods("PUT")
	protected.HandleFunc("/users/{id}", controllers.DeleteUser).Methods("DELETE")

	// CORS + logging middleware
	return middleware.Chain(r, middleware.CORS, middleware.Logging, middleware.Recover)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}