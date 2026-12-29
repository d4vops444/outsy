#!/usr/bin/env bash
# Runs inside a throw-away container on the routing network, started by check-logs.ps1.
# Sends requests with unmistakable coordinates (and some invalid ones, which log error messages).
post() { curl -s -m 20 -o /dev/null -H 'Content-Type: application/json' -d "$2" "http://valhalla:8002/$1"; }
post isochrone '{"locations":[{"lat":41.60917,"lon":-8.31777}],"costing":"auto","contours":[{"time":15}],"polygons":true}'
post locate '{"locations":[{"lat":41.60917,"lon":-8.31777}],"costing":"pedestrian"}'
post isochrone '{"locations":[{"lat":41.52733,"lon":-8.83219}],"costing":"pedestrian","contours":[{"time":15}]}'
post isochrone '{"locations":[{"lat":41.60917,"lon":-8.31777}],"costing":"nope","contours":[{"time":15}]}'
post isochrone '{"locations":[{"lat":41.60917,"lon":-8.31777}],"costing":"auto","contours":[{"time":90}]}'
