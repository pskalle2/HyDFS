

server: ./cmd/server/main.go
	go build -o ./bin/server ./cmd/server

client: ./cmd/client/main.go
	go build -o ./bin/client ./cmd/client

plot_a_overheads: ./cmd/plot_a_overheads/main.go
	go build -o ./bin/plot_a_overheads ./cmd/plot_a_overheads

plot_b_rebalancing: ./cmd/plot_b_rebalancing/main.go
	go build -o ./bin/plot_b_rebalancing ./cmd/plot_b_rebalancing

plot_c_merge: ./cmd/plot_c_merge/main.go
	go build -o ./bin/plot_c_merge ./cmd/plot_c_merge

plot_d_submerge: ./cmd/plot_d_submerge/main.go
	go build -o ./bin/plot_d_submerge ./cmd/plot_d_submerge

all: server client plot_a_overheads plot_b_rebalancing plot_c_merge plot_d_submerge

clean:
	rm -f ./bin/client ./bin/server ./bin/plot_a_overheads ./bin/plot_b_rebalancing ./bin/plot_c_merge ./bin/plot_d_submerge