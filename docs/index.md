---
layout: default
title: movie-watcher
description: A small Go app for practising Redis patterns, and the notes from deploying it.
series: Project notes
---

A small Go app for practising the Redis patterns you meet everywhere: a read-aside cache for the movie list, an atomic view counter, a distributed lock for seat booking, and a trending board built on a sorted set. Postgres holds the source of truth.

These pages are the deploy notes: how it went from a laptop to `https://movie-watcher.duckdns.org`, mistakes included.

## Series

{% assign posts = site.pages | where_exp: "p", "p.path contains 'posts/'" | sort: "date" %}
<ul class="post-list">
{% for post in posts %}
  <li>
    <a class="post-card" href="{{ post.url | relative_url }}">
      <span class="post-card-kicker">{{ post.series }}</span>
      <strong>{{ post.title }}</strong>
      <span>{{ post.description }}</span>
    </a>
  </li>
{% endfor %}
  <li>
    <div class="post-card is-upcoming">
      <span class="post-card-kicker">Part 2 · coming next</span>
      <strong>Moving to k3s</strong>
      <span>Compose becomes Deployments, StatefulSets and an Ingress; images move to GHCR.</span>
    </div>
  </li>
</ul>

## Stack

Go (chi) · Postgres 15 · Redis 7 · Podman rootless · Traefik v3 · AWS EC2 (Graviton) · DuckDNS · Let's Encrypt

Source: [github.com/callmenguyen/movie-watcher](https://github.com/callmenguyen/movie-watcher)
