package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"go-redis-cinema/orchestrator"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NewRouter wires the API routes and the static frontend.
func NewRouter(orc *orchestrator.CinemaOrchestrator, staticDir string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// API 1: Get Movies (Read-Aside Cache)
	r.Get("/movies", func(w http.ResponseWriter, r *http.Request) {
		movies, err := orc.GetMovies(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, movies)
	})

	// API 2: Increment Views (Atomic Counter)
	r.Get("/view", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.URL.Query().Get("id"))
		views, err := orc.IncrementMovieViews(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]interface{}{
			"movie_id": id,
			"views":    views,
		})
	})

	// API 3: Book Seat (Distributed Lock)
	r.Get("/book", func(w http.ResponseWriter, r *http.Request) {
		seat := r.URL.Query().Get("seat")
		user := r.URL.Query().Get("user")
		if err := orc.BookSeatWithLock(r.Context(), seat, user); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// API 4: Trending Movies (Sorted Set)
	r.Get("/trending", func(w http.ResponseWriter, r *http.Request) {
		top, err := orc.GetTrendingMovies(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, top)
	})

	// Frontend
	r.Handle("/*", http.FileServer(http.Dir(staticDir)))

	return r
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
