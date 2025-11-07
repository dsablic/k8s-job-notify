package kubernetes

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// GetJobLogs fetches logs from the most recently failed pod for a given job
func (c *Client) GetJobLogs(namespace, jobName string, maxLines int) (string, error) {
	// Find all pods for this job
	labelSelector := fmt.Sprintf("job-name=%s", jobName)
	pods, err := c.clientset.CoreV1().Pods(namespace).List(context.Background(), metav1.ListOptions{
		LabelSelector: labelSelector,
	})
	if err != nil {
		return "", fmt.Errorf("failed to list pods: %w", err)
	}

	if len(pods.Items) == 0 {
		return "", fmt.Errorf("no pods found for job")
	}

	// Find the most recently failed pod
	failedPod, err := findMostRecentlyFailedPod(pods.Items)
	if err != nil {
		return "", err
	}

	// Get logs from failed containers in that pod
	logs, err := c.getFailedContainersLogs(namespace, failedPod, maxLines)
	if err != nil {
		return "", err
	}

	return logs, nil
}

// findMostRecentlyFailedPod returns the most recently created failed pod
func findMostRecentlyFailedPod(pods []corev1.Pod) (*corev1.Pod, error) {
	var failedPods []corev1.Pod

	for _, pod := range pods {
		if pod.Status.Phase == corev1.PodFailed {
			failedPods = append(failedPods, pod)
		}
	}

	if len(failedPods) == 0 {
		return nil, fmt.Errorf("no failed pods found")
	}

	// Sort by creation timestamp descending (most recent first)
	sort.Slice(failedPods, func(i, j int) bool {
		return failedPods[i].CreationTimestamp.After(failedPods[j].CreationTimestamp.Time)
	})

	return &failedPods[0], nil
}

// getFailedContainersLogs fetches logs from all failed containers in a pod
func (c *Client) getFailedContainersLogs(namespace string, pod *corev1.Pod, maxLines int) (string, error) {
	var logBuilder strings.Builder
	var failedContainers []string

	// Identify failed containers
	for _, containerStatus := range pod.Status.ContainerStatuses {
		if containerStatus.State.Terminated != nil && containerStatus.State.Terminated.ExitCode != 0 {
			failedContainers = append(failedContainers, containerStatus.Name)
		}
	}

	// Also check init containers
	for _, containerStatus := range pod.Status.InitContainerStatuses {
		if containerStatus.State.Terminated != nil && containerStatus.State.Terminated.ExitCode != 0 {
			failedContainers = append(failedContainers, containerStatus.Name)
		}
	}

	// Fallback: if no failed containers detected, include all containers
	if len(failedContainers) == 0 {
		logBuilder.WriteString("(no failed containers detected, showing all containers)\n\n")
		for _, container := range pod.Spec.Containers {
			failedContainers = append(failedContainers, container.Name)
		}
	}

	// Fetch logs for each failed container
	for i, containerName := range failedContainers {
		if i > 0 {
			logBuilder.WriteString("\n")
		}

		logBuilder.WriteString(fmt.Sprintf("[%s]\n", containerName))

		tailLines := int64(maxLines)
		logOptions := &corev1.PodLogOptions{
			Container: containerName,
			TailLines: &tailLines,
		}

		req := c.clientset.CoreV1().Pods(namespace).GetLogs(pod.Name, logOptions)
		logStream, err := req.Stream(context.Background())
		if err != nil {
			logBuilder.WriteString(fmt.Sprintf("Error fetching logs: %v\n", err))
			continue
		}

		logBytes, err := io.ReadAll(logStream)
		logStream.Close()
		if err != nil {
			logBuilder.WriteString(fmt.Sprintf("Error reading logs: %v\n", err))
			continue
		}

		if len(logBytes) == 0 {
			logBuilder.WriteString("(no logs available)\n")
		} else {
			logBuilder.Write(logBytes)
			// Ensure logs end with newline
			if logBytes[len(logBytes)-1] != '\n' {
				logBuilder.WriteString("\n")
			}
		}
	}

	return logBuilder.String(), nil
}
