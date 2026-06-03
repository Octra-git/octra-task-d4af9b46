package controllers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"backend/config"
	"backend/utils"

	"golang.org/x/crypto/bcrypt"
)

type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type AuthResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	UserID       int64  `json:"user_id"`
	Email        string `json:"email"`
}

func Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || len(req.Password) < 6 {
		utils.WriteError(w, http.StatusBadRequest, "invalid email or password (min 6 chars)")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "could not hash password")
		return
	}

	var userID int64
	if config.DB != nil {
		err = config.DB.QueryRow(
			`INSERT INTO users (email, password_hash, name) VALUES ($1,$2,$3) RETURNING id`,
			req.Email, string(hash), req.Name,
		).Scan(&userID)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate") {
				utils.WriteError(w, http.StatusConflict, "email already registered")
				return
			}
			utils.WriteError(w, http.StatusInternalServerError, "db error: "+err.Error())
			return
		}
	} else {
		userID = 1
	}

	access, refresh, err := utils.GenerateTokenPair(userID, req.Email)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "token error")
		return
	}

	utils.WriteJSON(w, http.StatusCreated, AuthResponse{
		AccessToken:  access,
		RefreshToken: refresh,
		UserID:       userID,
		Email:        req.Email,
	})
}

func Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	if config.DB == nil {
		utils.WriteError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}

	var (
		id       int64
		passHash string
		active   bool
	)
	err := config.DB.QueryRow(
		`SELECT id, password_hash, active FROM users WHERE email=$1`, req.Email,
	).Scan(&id, &passHash, &active)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.WriteError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		utils.WriteError(w, http.StatusInternalServerError, "db error")
		return
	}
	if !active {
		utils.WriteError(w, http.StatusForbidden, "account disabled")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passHash), []byte(req.Password)); err != nil {
		utils.WriteError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	access, refresh, err := utils.GenerateTokenPair(id, req.Email)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "token error")
		return
	}

	utils.WriteJSON(w, http.StatusOK, AuthResponse{
		AccessToken:  access,
		RefreshToken: refresh,
		UserID:       id,
		Email:        req.Email,
	})
}

func RefreshToken(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	claims, err := utils.ParseToken(req.RefreshToken)
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	if claims.Type != "refresh" {
		utils.WriteError(w, http.StatusUnauthorized, "not a refresh token")
		return
	}
	access, refresh, err := utils.GenerateTokenPair(claims.UserID, claims.Email)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "token error")
		return
	}
	utils.WriteJSON(w, http.StatusOK, AuthResponse{
		AccessToken:  access,
		RefreshToken: refresh,
		UserID:       claims.UserID,
		Email:        claims.Email,
	})
}

func GetCurrentUser(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value("user_id").(int64)
	email, _ := r.Context().Value("email").(string)
	utils.WriteJSON(w, http.StatusOK, map[string]interface{}{
		"id":    userID,
		"email": email,
		"at":    time.Now().UTC(),
	})
}