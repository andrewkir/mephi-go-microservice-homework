package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/gorilla/mux"

	"go-microservice/models"
	"go-microservice/services"
	"go-microservice/utils"
)

type UserHandler struct {
	users  *services.UserService
	events *utils.AsyncEvents
}

func RegisterUserRoutes(router *mux.Router, users *services.UserService, events *utils.AsyncEvents) {
	h := &UserHandler{users: users, events: events}
	router.HandleFunc("/api/users", h.list).Methods(http.MethodGet)
	router.HandleFunc("/api/users", h.create).Methods(http.MethodPost)
	router.HandleFunc("/api/users/{id}", h.get).Methods(http.MethodGet)
	router.HandleFunc("/api/users/{id}", h.update).Methods(http.MethodPut)
	router.HandleFunc("/api/users/{id}", h.delete).Methods(http.MethodDelete)
}

func (h *UserHandler) list(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, h.users.List())
}

func (h *UserHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := h.readID(w, r)
	if !ok {
		return
	}
	user, ok := h.users.Get(id)
	if !ok {
		h.fail(w, r, http.StatusNotFound, "user not found")
		return
	}
	h.writeJSON(w, r, http.StatusOK, user)
}

func (h *UserHandler) create(w http.ResponseWriter, r *http.Request) {
	user, ok := h.readUser(w, r)
	if !ok {
		return
	}
	user = h.users.Create(user)
	h.events.UserChanged("CREATE", user.ID)
	w.Header().Set("Location", "/api/users/"+strconv.Itoa(user.ID))
	h.writeJSON(w, r, http.StatusCreated, user)
}

func (h *UserHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.readID(w, r)
	if !ok {
		return
	}
	user, ok := h.readUser(w, r)
	if !ok {
		return
	}
	user, ok = h.users.Update(id, user)
	if !ok {
		h.fail(w, r, http.StatusNotFound, "user not found")
		return
	}
	h.events.UserChanged("UPDATE", user.ID)
	h.writeJSON(w, r, http.StatusOK, user)
}

func (h *UserHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := h.readID(w, r)
	if !ok {
		return
	}
	if !h.users.Delete(id) {
		h.fail(w, r, http.StatusNotFound, "user not found")
		return
	}
	h.events.UserChanged("DELETE", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *UserHandler) readID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id < 1 {
		h.fail(w, r, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

func (h *UserHandler) readUser(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	var user models.User
	body := http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(body)
	err := decoder.Decode(&user)
	if err == nil {
		err = decoder.Decode(new(json.RawMessage))
		if err == io.EOF {
			err = nil
		} else if err == nil {
			err = errors.New("multiple JSON values")
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			h.fail(w, r, http.StatusRequestEntityTooLarge, "request body too large")
		} else {
			h.fail(w, r, http.StatusBadRequest, "expected one JSON object")
		}
		return models.User{}, false
	}
	user.Name = strings.TrimSpace(user.Name)
	user.Email = strings.TrimSpace(user.Email)
	if user.Name == "" {
		h.fail(w, r, http.StatusBadRequest, "name is required")
		return models.User{}, false
	}
	address, err := mail.ParseAddress(user.Email)
	if err != nil || address.Address != user.Email {
		h.fail(w, r, http.StatusBadRequest, "a valid email is required")
		return models.User{}, false
	}
	return user, true
}

func (h *UserHandler) fail(w http.ResponseWriter, r *http.Request, status int, reason string) {
	h.events.RequestFailed(r.Method, status, reason)
	http.Error(w, reason, status)
}

func (h *UserHandler) writeJSON(w http.ResponseWriter, r *http.Request, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		h.events.RequestFailed(r.Method, status, "could not write HTTP response")
	}
}
