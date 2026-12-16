# CineRec

CineRec is a movie recommendation project with a Go and PostgreSQL API and a set of Jupyter notebooks for exploring and evaluating recommendation algorithms.

## Project layout

- `backend/` — Go HTTP API, PostgreSQL repositories, database migrations, and tests. See [backend/README.md](backend/README.md) for setup and API details.
- `ml/notebooks/` — exploratory analysis and recommendation experiments, from baselines and nearest-neighbor methods to hybrid and learning-to-rank approaches.
- `ml/requirements.txt` — Python dependencies for the notebooks.
- `data/raw/` and `data/processed/` — source and prepared movie-rating data used by the experiments.

## Start the API

```sh
cd backend
go run ./cmd/api
```

The API listens on port `8080` by default. Database connection settings are read from the local environment; keep credentials in an untracked `.env` file. See [backend/README.md](backend/README.md) for endpoints and verification commands.

## Run the ML notebooks

Install the dependencies from `ml/requirements.txt`, then open the notebooks in `ml/notebooks/` with Jupyter. Run them in numerical order to follow the progression from data exploration through model evaluation.
