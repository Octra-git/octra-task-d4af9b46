package controllers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"backend/config"
	"backend/utils"

	"github.com/gorilla/mux"
)

type User struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Active bool   `json:"active"`
}

func ListUsers(w http.ResponseWriter, r *http.Request) {
	if config.DB == nil {
		utils.WriteJSON(w, http.StatusOK, map[string]interface{}{"data": []User{}, "page": 1, "limit": 20})
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	rows, err := config.DB.Query(
		`SELECT id, email, COALESCE(name,''), role, active FROM users ORDER BY id LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "db error")
		return
	}
	defer rows.Close()

	users := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Active); err == nil {
			users = append(users, u)
		}
	}
	utils.WriteJSON(w, http.StatusOK, map[string]interface{}{
		"data":  users,
		"page":  page,
		"limit": limit,
	})
}

func GetUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if config.DB == nil {
		utils.WriteError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	var u User
	err = config.DB.QueryRow(
		`SELECT id,email,COALESCE(name,''),role,active FROM users WHERE id=$1`, id,
	).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Active)
	if err != nil {
		utils.WriteError(w, http.StatusNotFound, "user not found")
		return
	}
	utils.WriteJSON(w, http.StatusOK, u)
}

func UpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	authID, _ := r.Context().Value("user_id").(int64)
	if authID != id {
		utils.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	var body struct {
		Name   string `json:"name"`
		Active *bool  `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if config.DB == nil {
		utils.WriteError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	active := true
	if body.Active != nil {
		active = *body.Active
	}
	_, err = config.DB.Exec(
		`UPDATE users SET name=$1, active=$2, updated_at=NOW() WHERE id=$3`,
		body.Name, active, id,
	)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "db error")
		return
	}
	utils.WriteJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func DeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	authID, _ := r.Context().Value("user_id").(int64)
	if authID != id {
		utils.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if config.DB == nil {
		utils.WriteError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if _, err := config.DB.Exec(`DELETE FROM users WHERE id=$1`, id); err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "db error")
		return
	}
	utils.WriteJSON(w, http.StatusNoContent, nil)
}